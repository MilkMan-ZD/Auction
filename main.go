package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"time"
)

type Bid struct {
	User  string  `json:"user"`
	Price float64 `json:"price"`
}

type Lot struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	EndsAt   int64   `json:"ends_at"`
	Closed   bool    `json:"closed"`
	Bids     []Bid   `json:"bids"`
	MaxPrice float64 `json:"-"`
	Leader   string  `json:"-"`
}

type PageData struct {
	Lots    []Lot
	Message string
	MsgType string
}

var db struct {
	Lots []Lot `json:"lots"`
}

func loadDB() {
	data, _ := os.ReadFile("db.json")
	json.Unmarshal(data, &db)
}

func saveDB() {
	data, _ := json.MarshalIndent(db, "", "  ")
	os.WriteFile("db.json", data, 0644)
}

func computeLotStats() {
	for i := range db.Lots {
		var max float64
		var leader string
		for _, b := range db.Lots[i].Bids {
			if b.Price > max {
				max = b.Price
				leader = b.User
			}
		}
		db.Lots[i].MaxPrice = max
		db.Lots[i].Leader = leader
	}
}

func formatTime(unix int64) string {
	remaining := unix - time.Now().Unix()
	if remaining <= 0 {
		return "Завершён"
	}
	m := remaining / 60
	s := remaining % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

const tmpl = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="UTF-8">
<title>Аукцион</title>
<meta http-equiv="refresh" content="5">
<style>
body { font-family: sans-serif; max-width: 700px; margin: 30px auto; background: #fff; }
.card {
  background: #fff;
  border: 1px solid #eee;
  border-radius: 12px;
  padding: 20px;
  margin-bottom: 20px;
  box-shadow: 0 4px 6px rgba(0,0,0,0.07), 0 10px 24px rgba(0,0,0,0.06);
}
h1 { text-align: center; }
h2 { font-size: 15px; margin: 0 0 10px; }
input, select, button { padding: 6px 10px; margin: 4px 4px 4px 0; border: 1px solid #ccc; border-radius: 4px; }
button { background: #222; color: #fff; border: none; cursor: pointer; }
button:hover { background: #444; }
button.finish { background: #b00; }
button.finish:hover { background: #d00; }
table { width: 100%; border-collapse: collapse; }
th, td { padding: 8px; text-align: left; border-bottom: 1px solid #eee; }
th { background: #fafafa; font-size: 13px; color: #666; }
.price { font-weight: bold; color: #2a7a2a; }
.winner { color: #2a7a2a; font-weight: bold; }
.closed { color: #999; font-style: italic; }
.timer { font-weight: bold; color: #b00; }
.msg { padding: 10px; border-radius: 6px; margin-bottom: 15px; }
.msg.success { background: #d4edda; color: #155724; border: 1px solid #c3e6cb; }
.msg.error { background: #f8d7da; color: #721c24; border: 1px solid #f5c6cb; }
</style>
</head>
<body>
<h1>Аукцион</h1>

{{if .Message}}
<div class="msg {{.MsgType}}">{{.Message}}</div>
{{end}}

<div class="card">
  <h2>Добавить лот</h2>
  <form method="POST" action="/add">
    <input name="title" type="text" placeholder="Название" required>
    <button type="submit">Добавить</button>
  </form>
</div>

<div class="card">
  <h2>Сделать ставку</h2>
  <form method="POST" action="/bid">
    <select name="lot_id" required>
      <option value="">Выберите лот</option>
      {{range .Lots}}
        {{if not .Closed}}
          <option value="{{.ID}}">{{.ID}} - {{.Title}}</option>
        {{end}}
      {{end}}
    </select>
    <input name="user" type="text" value="Гость" required>
    <input name="price" type="number" placeholder="Сумма" required>
    <button type="submit">Ставка</button>
  </form>
</div>

<div class="card">
  <h2>Итоги аукциона</h2>
  {{range .Lots}}
    {{if .Closed}}
      {{if .Leader}}
        <div><b>{{.Title}}</b> — победил <span class="winner">{{.Leader}}</span> за {{.MaxPrice}} руб.</div>
      {{end}}
    {{end}}
  {{end}}
</div>

<div class="card">
  <h2>Лоты</h2>
  <table>
    <thead><tr><th>ID</th><th>Название</th><th>Лидер</th><th>Макс.</th><th>Кол-во ставок</th><th>Время</th><th></th></tr></thead>
    <tbody>
    {{range .Lots}}
      <tr>
        <td>{{.ID}}</td>
        <td>{{.Title}}{{if .Closed}} <span class="closed">(завершён)</span>{{end}}</td>
        <td>{{if .Leader}}{{.Leader}}{{else}}—{{end}}</td>
        <td class="price">{{if .MaxPrice}}{{.MaxPrice}} руб.{{else}}—{{end}}</td>
        <td>{{len .Bids}}</td>
        <td class="timer">{{formatTime .EndsAt}}</td>
        <td>
          {{if not .Closed}}
            <form method="POST" action="/finish/{{.ID}}" style="display:inline">
              <button type="submit" class="finish">Завершить</button>
            </form>
          {{end}}
        </td>
      </tr>
    {{end}}
    </tbody>
  </table>
</div>

</body>
</html>`

func main() {
	loadDB()

	funcMap := template.FuncMap{
		"formatTime": formatTime,
	}

	t := template.Must(template.New("page").Funcs(funcMap).Parse(tmpl))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().Unix()
		for i := range db.Lots {
			if !db.Lots[i].Closed && db.Lots[i].EndsAt > 0 && now >= db.Lots[i].EndsAt {
				db.Lots[i].Closed = true
			}
		}
		computeLotStats()
		saveDB()

		msg := r.URL.Query().Get("msg")
		msgType := r.URL.Query().Get("type")
		if msgType == "" {
			msgType = "success"
		}

		data := PageData{
			Lots:    db.Lots,
			Message: msg,
			MsgType: msgType,
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		t.Execute(w, data)
	})

	http.HandleFunc("/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/?msg=Метод не разрешён&type=error", http.StatusSeeOther)
			return
		}
		title := r.FormValue("title")
		if title == "" {
			http.Redirect(w, r, "/?msg=Название обязательно&type=error", http.StatusSeeOther)
			return
		}
		id := 1
		for _, l := range db.Lots {
			if l.ID >= id {
				id = l.ID + 1
			}
		}
		db.Lots = append(db.Lots, Lot{
			ID:     id,
			Title:  title,
			EndsAt: time.Now().Add(60 * time.Second).Unix(),
			Bids:   []Bid{},
		})
		saveDB()
		http.Redirect(w, r, "/?msg=Лот добавлен&type=success", http.StatusSeeOther)
	})

	http.HandleFunc("/bid", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/?msg=Метод не разрешён&type=error", http.StatusSeeOther)
			return
		}
		lotID, _ := strconv.Atoi(r.FormValue("lot_id"))
		user := r.FormValue("user")
		price, _ := strconv.ParseFloat(r.FormValue("price"), 64)

		for i := range db.Lots {
			if db.Lots[i].ID == lotID {
				if db.Lots[i].Closed {
					http.Redirect(w, r, "/?msg=Лот уже завершён&type=error", http.StatusSeeOther)
					return
				}
				if time.Now().Unix() >= db.Lots[i].EndsAt {
					db.Lots[i].Closed = true
					saveDB()
					http.Redirect(w, r, "/?msg=Время вышло&type=error", http.StatusSeeOther)
					return
				}
				if price <= db.Lots[i].MaxPrice {
					http.Redirect(w, r, fmt.Sprintf("/?msg=Ставка должна быть больше %.0f&type=error", db.Lots[i].MaxPrice), http.StatusSeeOther)
					return
				}
				db.Lots[i].Bids = append(db.Lots[i].Bids, Bid{User: user, Price: price})
				saveDB()
				http.Redirect(w, r, "/?msg=Ставка принята&type=success", http.StatusSeeOther)
				return
			}
		}
		http.Redirect(w, r, "/?msg=Лот не найден&type=error", http.StatusSeeOther)
	})

	http.HandleFunc("/finish/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/?msg=Метод не разрешён&type=error", http.StatusSeeOther)
			return
		}
		idStr := r.URL.Path[len("/finish/"):]
		id, _ := strconv.Atoi(idStr)
		for i := range db.Lots {
			if db.Lots[i].ID == id {
				db.Lots[i].Closed = true
				saveDB()
				http.Redirect(w, r, "/?msg=Лот завершён&type=success", http.StatusSeeOther)
				return
			}
		}
		http.Redirect(w, r, "/?msg=Лот не найден&type=error", http.StatusSeeOther)
	})

	fmt.Println("Сервер: http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}