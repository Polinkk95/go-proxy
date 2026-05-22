package logger

import (
    "os"
    "time"

    "github.com/rs/zerolog"
    "github.com/rs/zerolog/log"
)

var Logger zerolog.Logger

func Init(level string, outputPath string) {

    var logLevel zerolog.Level
    switch level {
    case "debug":
        logLevel = zerolog.DebugLevel
    case "info":
        logLevel = zerolog.InfoLevel
    case "warn":
        logLevel = zerolog.WarnLevel
    case "error":
        logLevel = zerolog.ErrorLevel
    default:
        logLevel = zerolog.InfoLevel
    }

    zerolog.SetGlobalLevel(logLevel)
    zerolog.TimeFieldFormat = time.RFC3339Nano


    var output zerolog.ConsoleWriter
    if outputPath == "stdout" || outputPath == "" {
        output = zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339Nano}
        Logger = zerolog.New(output).With().Timestamp().Logger()
    } else {
        file, err := os.OpenFile(outputPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
        if err != nil {
            log.Fatal().Err(err).Msg("Failed to open log file")
        }
        Logger = zerolog.New(file).With().Timestamp().Logger()
    }
}

func Debug(msg string, fields map[string]interface{}) {
    event := Logger.Debug()
    for k, v := range fields {
        event = event.Interface(k, v)
    }
    event.Msg(msg)
}

func Info(msg string, fields map[string]interface{}) {
    event := Logger.Info()
    for k, v := range fields {
        event = event.Interface(k, v)
    }
    event.Msg(msg)
}

func Warn(msg string, fields map[string]interface{}) {
    event := Logger.Warn()
    for k, v := range fields {
        event = event.Interface(k, v)
    }
    event.Msg(msg)
}

func Error(msg string, fields map[string]interface{}) {
    event := Logger.Error()
    for k, v := range fields {
        event = event.Interface(k, v)
    }
    event.Msg(msg)
}

func Fatal(msg string, fields map[string]interface{}) {
    event := Logger.Fatal()
    for k, v := range fields {
        event = event.Interface(k, v)
    }
    event.Msg(msg)
}
