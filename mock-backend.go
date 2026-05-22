package main

import (
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "time"
)

func main() {
    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        response := map[string]interface{}{
            "message": "Mock Java Backend",
            "path":    r.URL.Path,
            "method":  r.Method,
            "time":    time.Now().Format(time.RFC3339),
            "headers": r.Header,
        }
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(response)
    })
    
    http.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
        users := []map[string]interface{}{
            {"id": 1, "name": "Alice", "email": "alice@example.com"},
            {"id": 2, "name": "Bob", "email": "bob@example.com"},
        }
        json.NewEncoder(w).Encode(users)
    })
    
    http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        fmt.Fprintf(w, `{"status":"ok","service":"mock-java"}`)
    })
    
    fmt.Println("? Mock Java backend running on http://localhost:8080")
    log.Fatal(http.ListenAndServe(":8080", nil))
}
