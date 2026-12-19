// Package migrations — SQL migratsiyalar binar ichiga joylanadi (embed):
// serverga alohida .sql fayl ko'chirish shart emas, `school-server migrate` yetarli.
//
// Fayl nomi: NNNNN_nomi.sql, ichida `-- +goose Up` va `-- +goose Down` bo'limlari.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
