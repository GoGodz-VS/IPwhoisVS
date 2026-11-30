// Package geoip — чтение локальных баз .mmdb (формат MaxMind) через mmap.
//
// Базы открываются через os mmap: весь файл НЕ грузится в память,
// RSS растёт только на реально прочитанные страницы. Именно поэтому
// сервис укладывается в 30–40 МБ вместе с базой города (~55 МБ на диске).
//
// Поддерживаются базы DB-IP Lite и стандартные GeoLite2 (совместимый формат).
// Наблюдатель Watch() подхватывает свежую базу по изменению mtime/size —
// update-geoip.sh просто заменяет файл, рестарт сервиса не нужен.
package geoip

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// имена файлов внутри каталога -data
const (
	cityFile = "dbip-city-lite.mmdb"
	asnFile  = "dbip-asn-lite.mmdb"
)

// DBKind — какая база (для Status()).
type DBKind int

const (
	CityDB DBKind = iota
	ASNDB
)

// Geo — обе базы и защита от гонок при горячей замене.
type Geo struct {
	dataDir string

	mu       sync.RWMutex
	city     *maxminddb.Reader
	asn      *maxminddb.Reader
	cityInfo fileInfo
	asnInfo  fileInfo
}

type fileInfo struct {
	mtime time.Time
	size  int64
}

// Result — плоский ответ геолокации для JSON-хендлеров.
// Все поля omitempty: чего нет в базе — того нет в ответе.
type Result struct {
	Found          bool    `json:"found"`
	CountryCode    string  `json:"country_code,omitempty"`
	Country        string  `json:"country,omitempty"`         // локализованное название (ru → en)
	CountryFlag    string  `json:"country_flag,omitempty"`    // флаг-эмодзи из кода страны
	Continent      string  `json:"continent,omitempty"`
	Region         string  `json:"region,omitempty"`          // субъект/штат/земля
	City           string  `json:"city,omitempty"`
	Postal         string  `json:"postal,omitempty"`
	Latitude       float64 `json:"latitude,omitempty"`
	Longitude      float64 `json:"longitude,omitempty"`
	Timezone       string  `json:"timezone,omitempty"`
	AccuracyRadius int     `json:"accuracy_km,omitempty"`     // радиус точности в км — честно показываем
	ASN            uint32  `json:"asn,omitempty"`             // номер автономной системы
	ASNOrg         string  `json:"asn_org,omitempty"`         // название организации/провайдера
}

// --- структуры для декодирования записей .mmdb (схема MaxMind/DB-IP) ---

type mmdbNames struct {
	Names map[string]string `maxminddb:"names"`
}

type mmdbCityRecord struct {
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
		mmdbNames
	} `maxminddb:"country"`
	Continent struct {
		Code string `maxminddb:"code"`
		mmdbNames
	} `maxminddb:"continent"`
	Subdivisions []struct {
		ISOCode string `maxminddb:"iso_code"`
		mmdbNames
	} `maxminddb:"subdivisions"`
	City mmdbNames `maxminddb:"city"`
	Postal struct {
		Code string `maxminddb:"code"`
	} `maxminddb:"postal"`
	Location struct {
		Latitude       float64 `maxminddb:"latitude"`
		Longitude      float64 `maxminddb:"longitude"`
		TimeZone       string  `maxminddb:"time_zone"`
		AccuracyRadius uint16  `maxminddb:"accuracy_radius"`
	} `maxminddb:"location"`
}

type mmdbASNRecord struct {
	ASNumber uint32 `maxminddb:"autonomous_system_number"`
	ASOrg    string `maxminddb:"autonomous_system_organization"`
}

// Open открывает обе базы из каталога dataDir. Отсутствие файла — не ошибка
// (отдадим IP без гео), а вот битый файл — ошибка, чтобы заметить проблему на старте.
func Open(dataDir string) (*Geo, error) {
	g := &Geo{dataDir: dataDir}

	city, info, err := openDB(dataDir, cityFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cityFile, err)
	}
	g.city, g.cityInfo = city, info

	asn, info, err := openDB(dataDir, asnFile)
	if err != nil {
		if city != nil {
			city.Close()
		}
		return nil, fmt.Errorf("%s: %w", asnFile, err)
	}
	g.asn, g.asnInfo = asn, info

	return g, nil
}

func openDB(dataDir, name string) (*maxminddb.Reader, fileInfo, error) {
	path := dataDir + string(os.PathSeparator) + name
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			slog.Warn("база не найдена, геолокация недоступна", "path", path)
			return nil, fileInfo{}, nil
		}
		return nil, fileInfo{}, err
	}
	r, err := maxminddb.Open(path)
	if err != nil {
		return nil, fileInfo{}, err
	}
	return r, fileInfo{mtime: st.ModTime(), size: st.Size()}, nil
}

// Close освобождает mmap-дескрипторы.
func (g *Geo) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.city != nil {
		g.city.Close()
	}
	if g.asn != nil {
		g.asn.Close()
	}
	g.city, g.asn = nil, nil
}

// Lookup — геолокация + ASN одним вызовом. Никогда не паникует и не
// возвращает ошибку: отсутствие данных в базе — нормальный случай.
func (g *Geo) Lookup(ip netip.Addr) Result {
	var res Result

	g.mu.RLock()
	cityR, asnR := g.city, g.asn
	g.mu.RUnlock()

	if cityR != nil {
		var rec mmdbCityRecord
		if lookupDecode(cityR, ip, &rec) {
			res.Found = true
			res.CountryCode = rec.Country.ISOCode
			res.Country = pickName(rec.Country.Names)
			res.CountryFlag = flagEmoji(rec.Country.ISOCode)
			res.Continent = pickName(rec.Continent.Names)
			if len(rec.Subdivisions) > 0 {
				res.Region = pickName(rec.Subdivisions[0].Names)
			}
			res.City = pickName(rec.City.Names)
			res.Postal = rec.Postal.Code
			res.Latitude = rec.Location.Latitude
			res.Longitude = rec.Location.Longitude
			res.Timezone = rec.Location.TimeZone
			res.AccuracyRadius = int(rec.Location.AccuracyRadius)
		}
	}

	if asnR != nil {
		var rec mmdbASNRecord
		if lookupDecode(asnR, ip, &rec) {
			res.Found = true
			res.ASN = rec.ASNumber
			res.ASNOrg = rec.ASOrg
		}
	}

	return res
}

// lookupDecode выполняет поиск и декодирование, глуша все "не найдено/не декодировалось".
func lookupDecode(r *maxminddb.Reader, ip netip.Addr, dst any) bool {
	res := r.Lookup(ip)
	if !res.Found() {
		return false
	}
	if err := res.Decode(dst); err != nil {
		return false
	}
	return true
}

// Watch запускает фонового наблюдателя: раз в interval проверяет mtime/size
// баз и при изменении выполняет горячую замену. Старые readers закрываются
// с задержкой 10 минут — чтобы доработали запросы, начатые до замены.
func (g *Geo) Watch(ctx context.Context, interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				g.reloadIfChanged()
			}
		}
	}()
}

// reloadIfChanged проверяет оба файла; заменяет читателей только если ВСЕ
// новые базы открылись успешно (иначе откат целиком — половинчатое состояние хуже).
func (g *Geo) reloadIfChanged() {
	g.mu.RLock()
	curCity, curAsn := g.cityInfo, g.asnInfo
	g.mu.RUnlock()

	cityChanged := statChanged(g.dataDir, cityFile, curCity)
	asnChanged := statChanged(g.dataDir, asnFile, curAsn)
	if !cityChanged && !asnChanged {
		return
	}
	slog.Info("обнаружено обновление базы GeoIP, перезагружаю")

	city, cityInfo, err := openDB(g.dataDir, cityFile)
	if err != nil {
		slog.Error("перезагрузка city-базы не удалась, оставляю старую", "err", err)
		return
	}
	asn, asnInfo, err := openDB(g.dataDir, asnFile)
	if err != nil {
		slog.Error("перезагрузка asn-базы не удалась, оставляю старую", "err", err)
		if city != nil {
			city.Close()
		}
		return
	}

	g.mu.Lock()
	oldCity, oldAsn := g.city, g.asn
	g.city, g.cityInfo = city, cityInfo
	g.asn, g.asnInfo = asn, asnInfo
	g.mu.Unlock()

	// Закрываем старые mmap с запасом: параллельные Lookup уже взяли
	// указатель на старого reader — даём им 10 минут на завершение.
	time.AfterFunc(10*time.Minute, func() {
		if oldCity != nil {
			oldCity.Close()
		}
		if oldAsn != nil {
			oldAsn.Close()
		}
	})
}

func statChanged(dataDir, name string, cur fileInfo) bool {
	st, err := os.Stat(dataDir + string(os.PathSeparator) + name)
	if err != nil {
		return false
	}
	return !st.ModTime().Equal(cur.mtime) || st.Size() != cur.size
}

// Status — человекочитаемое состояние базы для /healthz и лога старта.
func (g *Geo) Status(kind DBKind) string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	switch kind {
	case CityDB:
		return statusStr(g.city, g.cityInfo)
	case ASNDB:
		return statusStr(g.asn, g.asnInfo)
	}
	return "?"
}

func statusStr(r *maxminddb.Reader, fi fileInfo) string {
	if r == nil {
		return "нет файла"
	}
	return fmt.Sprintf("%d КБ, изменена %s", fi.size/1024, fi.mtime.Format("2006-01-02"))
}

// pickName выбирает локализованное название: сначала русское, потом английское,
// потом любое первое (порядок ключей map не гарантирован, но это лучше пустоты).
func pickName(names map[string]string) string {
	if n, ok := names["ru"]; ok && n != "" {
		return n
	}
	if n, ok := names["en"]; ok && n != "" {
		return n
	}
	for _, n := range names {
		if n != "" {
			return n
		}
	}
	return ""
}

// flagEmoji превращает "RU" в 🇷🇺 (regional indicator symbols).
func flagEmoji(cc string) string {
	if len(cc) != 2 {
		return ""
	}
	runes := []rune{
		0x1F1E6 + rune(cc[0]-'A'),
		0x1F1E6 + rune(cc[1]-'A'),
	}
	// Проверим, что код вообще латиница A–Z.
	if cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
		return ""
	}
	return string(runes)
}
