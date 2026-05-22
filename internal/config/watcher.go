package config

import (
    "log"
    "time"

    "github.com/fsnotify/fsnotify"
)

type ConfigWatcher struct {
    path      string
    watcher   *fsnotify.Watcher
    onReload  func(*Config)//функция которая вызывается при изменении
}

func NewWatcher(path string, onReload func(*Config)) (*ConfigWatcher, error) {
    watcher, err := fsnotify.NewWatcher()
    if err != nil {
        return nil, err
    }

    if err := watcher.Add(path); err != nil { //добавляет файл в список наблюдаемых
        watcher.Close()
        return nil, err
    }

    return &ConfigWatcher{
        path:     path,
        watcher:  watcher,
        onReload: onReload,
    }, nil
}

func (w *ConfigWatcher) Start() {
    go func() { //запускаем параллельно
        debounceTimer := time.NewTimer(0)
        <-debounceTimer.C 

        for { //бесконечный цикл ожидания событий
            select {
            case event, ok := <-w.watcher.Events:
                if !ok {
                    return
                }
                //определяет тип события
                if event.Op&fsnotify.Write == fsnotify.Write ||
                   event.Op&fsnotify.Create == fsnotify.Create ||
                   event.Op&fsnotify.Remove == fsnotify.Remove {
                    
                    debounceTimer.Stop()
                    debounceTimer = time.NewTimer(500 * time.Millisecond)
                }

            case <-debounceTimer.C:
                log.Println("[CONFIG] Config file changed, reloading...")
                if err := Reload(w.path); err != nil {
                    log.Printf("[CONFIG] Error reloading: %v", err)
                    continue
                }
                
                if w.onReload != nil {
                    w.onReload(Get())
                }
                log.Println("[CONFIG] Configuration reloaded successfully")

            case err, ok := <-w.watcher.Errors:
                if !ok {
                    return
                }
                log.Printf("[CONFIG] Watcher error: %v", err)
            }
        }
    }()
}

func (w *ConfigWatcher) Stop() {
    w.watcher.Close()
}
