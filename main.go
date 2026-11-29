package main

import (
	"database/sql"
	"embed"
	"encoding/csv"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html static/*
var files embed.FS
var db *sql.DB
var tmpl *template.Template
var zone = time.FixedZone("WIB", 7*3600)

type Menu struct {
	ID                   int64
	Name, Category, Icon string
	Price                int64
	Active               bool
	Sold                 int64
}
type Entry struct {
	ID                                        int64
	Kind, Name, Category, Payment, Date, Time string
	Amount                                    int64
	Quantity                                  int64
}
type Bar struct {
	Label  string
	Height int
	Amount int64
}
type Page struct {
	Title, Path, Date, Today, From, To, Search, Category, Shop string
	Menus                                                      []Menu
	Entries                                                    []Entry
	Bars                                                       []Bar
	Revenue, Expense, Balance, Count, Average                  int64
	Max                                                        int64
	Error, Form                                                string
	Edit                                                       Menu
}

func money(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "−"
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + "Rp " + s
}
func now() time.Time { return time.Now().In(zone) }
func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "data/warung.db"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		log.Fatal(err)
	}
	var err error
	db, err = sql.Open("sqlite3", path+"?_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	schema := `CREATE TABLE IF NOT EXISTS menus(id INTEGER PRIMARY KEY,name TEXT NOT NULL,category TEXT NOT NULL,price INTEGER NOT NULL CHECK(price>0),icon TEXT NOT NULL DEFAULT 'meal',active INTEGER NOT NULL DEFAULT 1);
 CREATE TABLE IF NOT EXISTS entries(id INTEGER PRIMARY KEY,kind TEXT NOT NULL,name TEXT NOT NULL,category TEXT NOT NULL,amount INTEGER NOT NULL CHECK(amount>0),payment TEXT NOT NULL,quantity INTEGER NOT NULL DEFAULT 0,date TEXT NOT NULL,created_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS sale_items(entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,menu_id INTEGER NOT NULL REFERENCES menus(id),name TEXT NOT NULL,quantity INTEGER NOT NULL,price INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
 INSERT OR IGNORE INTO settings VALUES('shop','Warung Kita');
 CREATE INDEX IF NOT EXISTS entries_date ON entries(date);
 CREATE TABLE IF NOT EXISTS auth_sessions(token_hash TEXT PRIMARY KEY,expires_at INTEGER NOT NULL);
 CREATE INDEX IF NOT EXISTS auth_sessions_expiry ON auth_sessions(expires_at);
 CREATE TABLE IF NOT EXISTS auth_attempts(address TEXT PRIMARY KEY,attempts INTEGER NOT NULL,window_start INTEGER NOT NULL);`
	if _, err = db.Exec(schema); err != nil {
		log.Fatal(err)
	}
	if err = configurePassword(); err != nil {
		log.Fatal(err)
	}
	var count int
	db.QueryRow("SELECT COUNT(*) FROM menus").Scan(&count)
	if count == 0 {
		_, err = db.Exec(`INSERT INTO menus(name,category,price,icon) VALUES('Nasi Goreng Spesial','Makanan',18000,'rice'),('Ayam Goreng + Nasi','Makanan',22000,'meal'),('Mie Goreng','Makanan',16000,'noodle'),('Soto Ayam','Makanan',18000,'soup'),('Es Teh Manis','Minuman',5000,'drink'),('Es Jeruk','Minuman',7000,'drink')`)
		if err != nil {
			log.Fatal(err)
		}
	}
	tmpl = template.Must(template.New("").Funcs(template.FuncMap{"money": money, "icon": icon, "eqs": func(a, b string) bool { return a == b }}).ParseFS(files, "templates/*.html"))
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServer(http.FS(files)))
	mux.HandleFunc("GET /login", loginPage)
	mux.HandleFunc("POST /login", login)
	mux.HandleFunc("POST /logout", logout)
	mux.HandleFunc("GET /", page)
	mux.HandleFunc("GET /form/{kind}", form)
	mux.HandleFunc("POST /sales", saveSale)
	mux.HandleFunc("POST /expenses", saveExpense)
	mux.HandleFunc("POST /menu", saveMenu)
	mux.HandleFunc("POST /menu/{id}/toggle", toggleMenu)
	mux.HandleFunc("POST /entries/{id}/delete", deleteEntry)
	mux.HandleFunc("POST /settings", saveSettings)
	mux.HandleFunc("POST /password", changePassword)
	mux.HandleFunc("GET /export", export)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if r.Method == "POST" {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Permintaan ditolak", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, e := url.Parse(origin)
				if e != nil || u.Host != r.Host {
					http.Error(w, "Permintaan ditolak", 403)
					return
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		if r.URL.Path != "/login" && r.URL.Path != "/logout" && !strings.HasPrefix(r.URL.Path, "/static/") {
			valid, e := authenticated(r)
			if e != nil {
				fail(w, e)
				return
			}
			if !valid {
				redirect(w, r, "/login")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("Warung Kita siap di http://%s", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
func icon(name string) template.HTML {
	paths := map[string]string{
		"grid":    `<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>`,
		"receipt": `<path d="M5 3h14v18l-3-2-4 2-4-2-3 2V3Z"/><path d="M9 7h6M9 11h6M9 15h3"/>`, "wallet": `<path d="M20 8V5a2 2 0 0 0-2-2L4 6v13a2 2 0 0 0 2 2h14V8H5a2 2 0 0 1 0-4"/><path d="M20 12h-5v5h5"/>`, "meal": `<path d="M4 3v7a3 3 0 0 0 6 0V3M7 3v18M20 21V3c-4 2-5 7-5 10h5"/>`, "chart": `<path d="M4 3v17h17M8 15v-4M13 15V7M18 15v-6"/>`, "plus": `<path d="M12 5v14M5 12h14"/>`, "chevron": `<path d="m9 5 7 7-7 7"/>`, "down": `<path d="m6 9 6 6 6-6"/>`, "close": `<path d="m6 6 12 12M6 18 18 6"/>`, "search": `<circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 4 4"/>`, "calendar": `<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4M17 3v4M3 11h18"/>`, "download": `<path d="M12 3v12m-4-4 4 4 4-4M4 16v5h16v-5"/>`, "sun": `<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1 1M18 18l1 1M5 19l1-1M18 6l1-1"/>`, "settings": `<path d="M12 3 4 7v10l8 4 8-4V7l-8-4Z"/><circle cx="12" cy="12" r="3"/>`, "rice": `<path d="M3 12h18a9 9 0 0 1-18 0ZM8 8c-3-3 3-3 0-6M13 8c-3-3 3-3 0-6M18 8c-3-3 3-3 0-6M8 22h8"/>`, "noodle": `<path d="M3 12h18a9 9 0 0 1-18 0ZM6 8l14-6M6 5l14 1M8 22h8M9 10v5M13 9v6"/>`, "soup": `<path d="M3 12h18a9 9 0 0 1-18 0ZM8 22h8M8 8c-3-3 3-3 0-6M14 8c-3-3 3-3 0-6"/>`, "drink": `<path d="m6 8 2 13h8l2-13H6ZM13 8l2-6h5M6 12h12"/>`, "bag": `<rect x="4" y="7" width="16" height="14" rx="3"/><path d="M8 8V6a4 4 0 0 1 8 0v2"/>`, "check": `<path d="m5 12 4 4L19 6"/>`, "edit": `<path d="m15 4 5 5M4 20l5-1L21 7l-5-5L4 14v6Z"/>`, "trash": `<path d="M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7M14 10v7"/>`, "coin": `<circle cx="12" cy="12" r="9"/><path d="M15 8h-4a2 2 0 0 0 0 4h2a2 2 0 0 1 0 4H9M12 6v2M12 16v2"/>`}
	p := paths[name]
	if p == "" {
		p = paths["meal"]
	}
	return template.HTML(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + p + `</svg>`)
}
func shop() string {
	var s string
	db.QueryRow("SELECT value FROM settings WHERE key='shop'").Scan(&s)
	return s
}
func menus(active bool) ([]Menu, error) {
	q := "SELECT id,name,category,price,icon,active FROM menus"
	if active {
		q += " WHERE active=1"
	}
	q += " ORDER BY category,name"
	rows, e := db.Query(q)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var a []Menu
	for rows.Next() {
		var m Menu
		if e = rows.Scan(&m.ID, &m.Name, &m.Category, &m.Price, &m.Icon, &m.Active); e != nil {
			return nil, e
		}
		a = append(a, m)
	}
	return a, rows.Err()
}
func render(w http.ResponseWriter, name string, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if e := tmpl.ExecuteTemplate(w, name, p); e != nil {
		log.Printf("render: %v", e)
	}
}
func fail(w http.ResponseWriter, e error) {
	log.Print(e)
	http.Error(w, "Data belum dapat diproses. Silakan coba lagi.", 500)
}
func dateValid(s string) bool { _, e := time.Parse("2006-01-02", s); return e == nil }
func page(w http.ResponseWriter, r *http.Request) {
	titles := map[string]string{"/": "Ringkasan", "/sales": "Penjualan", "/expenses": "Pengeluaran", "/menu": "Daftar menu", "/reports": "Laporan"}
	title, ok := titles[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	today := now().Format("2006-01-02")
	p := Page{Path: r.URL.Path, Title: title, Today: today, Date: now().Format("02 Jan 2006"), Shop: shop(), Search: r.URL.Query().Get("q"), Category: r.URL.Query().Get("category"), From: today, To: today}
	if p.Path == "/reports" {
		p.From = now().Format("2006-01") + "-01"
	}
	for key, dst := range map[string]*string{"from": &p.From, "to": &p.To} {
		if s := r.URL.Query().Get(key); dateValid(s) {
			*dst = s
		}
	}
	if p.From > p.To {
		p.From, p.To = p.To, p.From
	}
	e := db.QueryRow(`SELECT COALESCE(SUM(CASE WHEN kind='sale' THEN amount ELSE 0 END),0),COALESCE(SUM(CASE WHEN kind='expense' THEN amount ELSE 0 END),0),COALESCE(SUM(CASE WHEN kind='sale' THEN 1 ELSE 0 END),0) FROM entries WHERE date BETWEEN ? AND ?`, p.From, p.To).Scan(&p.Revenue, &p.Expense, &p.Count)
	if e != nil {
		fail(w, e)
		return
	}
	p.Balance = p.Revenue - p.Expense
	if p.Count > 0 {
		p.Average = p.Revenue / p.Count
	}
	p.Menus, e = menus(false)
	if e != nil {
		fail(w, e)
		return
	}
	q := `SELECT id,kind,name,category,amount,payment,quantity,date,created_at FROM entries WHERE date BETWEEN ? AND ?`
	args := []any{p.From, p.To}
	if p.Path == "/sales" {
		q += " AND kind='sale'"
	}
	if p.Path == "/expenses" {
		q += " AND kind='expense'"
	}
	if p.Search != "" {
		q += " AND (name LIKE ? OR category LIKE ?)"
		args = append(args, "%"+p.Search+"%", "%"+p.Search+"%")
	}
	q += " ORDER BY id DESC"
	if p.Path == "/" {
		q += " LIMIT 5"
	}
	rows, e := db.Query(q, args...)
	if e != nil {
		fail(w, e)
		return
	}
	for rows.Next() {
		var t Entry
		if e = rows.Scan(&t.ID, &t.Kind, &t.Name, &t.Category, &t.Amount, &t.Payment, &t.Quantity, &t.Date, &t.Time); e != nil {
			rows.Close()
			fail(w, e)
			return
		}
		if len(t.Time) >= 16 {
			t.Time = t.Time[11:16]
		}
		p.Entries = append(p.Entries, t)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		fail(w, e)
		return
	}
	weekdays := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	for i := 6; i >= 0; i-- {
		d := now().AddDate(0, 0, -i)
		var n int64
		if e = db.QueryRow("SELECT COALESCE(SUM(amount),0) FROM entries WHERE kind='sale' AND date=?", d.Format("2006-01-02")).Scan(&n); e != nil {
			fail(w, e)
			return
		}
		if n > p.Max {
			p.Max = n
		}
		p.Bars = append(p.Bars, Bar{Label: weekdays[d.Weekday()], Amount: n})
	}
	for i := range p.Bars {
		if p.Max > 0 {
			p.Bars[i].Height = int(p.Bars[i].Amount * 100 / p.Max)
		}
	}
	render(w, "layout", p)
}
func form(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind != "sale" && kind != "expense" && kind != "menu" && kind != "settings" {
		http.NotFound(w, r)
		return
	}
	p := Page{Form: kind, Today: now().Format("2006-01-02"), Shop: shop()}
	var e error
	p.Menus, e = menus(true)
	if e != nil {
		fail(w, e)
		return
	}
	if kind == "menu" && r.URL.Query().Get("id") != "" {
		e = db.QueryRow("SELECT id,name,category,price,icon,active FROM menus WHERE id=?", r.URL.Query().Get("id")).Scan(&p.Edit.ID, &p.Edit.Name, &p.Edit.Category, &p.Edit.Price, &p.Edit.Icon, &p.Edit.Active)
		if e != nil {
			http.NotFound(w, r)
			return
		}
	}
	render(w, "form", p)
}
func invalid(w http.ResponseWriter, s string) {
	w.Header().Set("HX-Retarget", "#form-error")
	w.Header().Set("HX-Reswap", "innerHTML")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, template.HTMLEscapeString(s))
}
func redirect(w http.ResponseWriter, r *http.Request, path string) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", path)
		w.WriteHeader(200)
	} else {
		http.Redirect(w, r, path, 303)
	}
}
func parse(w http.ResponseWriter, r *http.Request) bool {
	if e := r.ParseForm(); e != nil {
		invalid(w, "Form tidak valid.")
		return false
	}
	return true
}
func saveSale(w http.ResponseWriter, r *http.Request) {
	if !parse(w, r) {
		return
	}
	date := r.FormValue("date")
	payment := r.FormValue("payment")
	if !dateValid(date) || (payment != "Tunai" && payment != "QRIS" && payment != "Transfer") {
		invalid(w, "Tanggal atau metode pembayaran tidak valid.")
		return
	}
	ms, e := menus(true)
	if e != nil {
		fail(w, e)
		return
	}
	type item struct {
		m Menu
		n int64
	}
	var items []item
	var total, qty int64
	var names []string
	for _, m := range ms {
		v := r.FormValue(fmt.Sprintf("qty_%d", m.ID))
		if v == "" {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 || n > 999 {
			invalid(w, "Jumlah menu harus 0–999.")
			return
		}
		if n > 0 {
			items = append(items, item{m, n})
			total += m.Price * n
			qty += n
			names = append(names, fmt.Sprintf("%d× %s", n, m.Name))
		}
	}
	if len(items) == 0 {
		invalid(w, "Pilih minimal satu menu.")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = "Pelanggan umum"
	}
	if len(name) > 100 {
		invalid(w, "Nama pelanggan terlalu panjang.")
		return
	}
	tx, e := db.Begin()
	if e != nil {
		fail(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`INSERT INTO entries(kind,name,category,amount,payment,quantity,date,created_at) VALUES('sale',?,?,?,?,?,?,?)`, name, strings.Join(names, ", "), total, payment, qty, date, now().Format(time.RFC3339))
	if e != nil {
		fail(w, e)
		return
	}
	id, e := res.LastInsertId()
	if e != nil {
		fail(w, e)
		return
	}
	for _, it := range items {
		if _, e = tx.Exec("INSERT INTO sale_items VALUES(?,?,?,?,?)", id, it.m.ID, it.m.Name, it.n, it.m.Price); e != nil {
			fail(w, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/sales?from="+date+"&to="+date+"&saved=1")
}
func saveExpense(w http.ResponseWriter, r *http.Request) {
	if !parse(w, r) {
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	cat := r.FormValue("category")
	n, e := strconv.ParseInt(r.FormValue("amount"), 10, 64)
	date := r.FormValue("date")
	if name == "" || len(name) > 200 || e != nil || n <= 0 || n > 1000000000 || !dateValid(date) || (cat != "Bahan baku" && cat != "Operasional" && cat != "Gaji" && cat != "Lainnya") {
		invalid(w, "Isi keterangan, kategori, tanggal, dan nominal Rp 1–1 miliar.")
		return
	}
	_, e = db.Exec(`INSERT INTO entries(kind,name,category,amount,payment,date,created_at) VALUES('expense',?,?,?,'Tunai',?,?)`, name, cat, n, date, now().Format(time.RFC3339))
	if e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/expenses?from="+date+"&to="+date+"&saved=1")
}
func saveMenu(w http.ResponseWriter, r *http.Request) {
	if !parse(w, r) {
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	cat := r.FormValue("category")
	price, e := strconv.ParseInt(r.FormValue("price"), 10, 64)
	if name == "" || len(name) > 100 || e != nil || price <= 0 || price > 10000000 || (cat != "Makanan" && cat != "Minuman" && cat != "Camilan") {
		invalid(w, "Isi nama menu dan harga Rp 1–10 juta.")
		return
	}
	ic := "meal"
	if cat == "Minuman" {
		ic = "drink"
	}
	if id := r.FormValue("id"); id != "" {
		_, e = db.Exec("UPDATE menus SET name=?,category=?,price=?,icon=? WHERE id=?", name, cat, price, ic, id)
	} else {
		_, e = db.Exec("INSERT INTO menus(name,category,price,icon) VALUES(?,?,?,?)", name, cat, price, ic)
	}
	if e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/menu?saved=1")
}
func toggleMenu(w http.ResponseWriter, r *http.Request) {
	if _, e := db.Exec("UPDATE menus SET active=1-active WHERE id=?", r.PathValue("id")); e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/menu")
}
func deleteEntry(w http.ResponseWriter, r *http.Request) {
	if _, e := db.Exec("DELETE FROM entries WHERE id=?", r.PathValue("id")); e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/reports")
}
func saveSettings(w http.ResponseWriter, r *http.Request) {
	if !parse(w, r) {
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 60 {
		invalid(w, "Nama warung harus 1–60 karakter.")
		return
	}
	if _, e := db.Exec("UPDATE settings SET value=? WHERE key='shop'", name); e != nil {
		fail(w, e)
		return
	}
	redirect(w, r, "/")
}
func export(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if !dateValid(from) || !dateValid(to) || from > to {
		http.Error(w, "Rentang tanggal tidak valid", 400)
		return
	}
	rows, e := db.Query("SELECT date,kind,name,category,amount,payment FROM entries WHERE date BETWEEN ? AND ? ORDER BY date,id", from, to)
	if e != nil {
		fail(w, e)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="laporan-warung.csv"`)
	fmt.Fprint(w, "\ufeff")
	cw := csv.NewWriter(w)
	defer cw.Flush()
	cw.Write([]string{"Tanggal", "Jenis", "Keterangan", "Detail / kategori", "Nominal (Rp)", "Pembayaran"})
	for rows.Next() {
		a := make([]string, 6)
		if e = rows.Scan(&a[0], &a[1], &a[2], &a[3], &a[4], &a[5]); e != nil {
			log.Print(e)
			return
		}
		for i, s := range a {
			if strings.ContainsAny(strings.TrimLeft(s, " \t\r\n")[:min(1, len(strings.TrimLeft(s, " \t\r\n")))], "=+-@") {
				a[i] = "'" + s
			}
		}
		cw.Write(a)
	}
	if e = rows.Err(); e != nil {
		log.Print(e)
	}
}
