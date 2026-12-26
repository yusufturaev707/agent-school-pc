// Package commands — server -> agent buyruqlarini bir nechta server instance'i orasida yetkazish.
//
// Kompyuter qaysi instance'ga ulanganini API bilmaydi. Shuning uchun:
//  1. API imzolangan buyruqni Redis ro'yxatiga qo'yadi:  device:<id>:commands  (10 daqiqa yashaydi)
//  2. va `commands:<id>` kanaliga signal chiqaradi (PUBLISH).
//  3. Har instance `commands:*` ga obuna (PSUBSCRIBE). Kompyuter o'ziga ulangan instance
//     ro'yxatni bo'shatib (Drain), buyruqlarni WebSocket orqali yuboradi.
//  4. Kompyuter o'sha paytda ulanmagan bo'lsa, buyruq ro'yxatda kutadi va keyingi
//     ulanishda (10 daqiqa ichida) yetkaziladi. Imzodagi muddat ham 10 daqiqa.
package commands

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// TTL — buyruq yashash muddati (imzodagi `e` bilan bir xil).
const TTL = 10 * time.Minute

const channelPrefix = "commands:"

func queueKey(deviceID string) string { return "device:" + deviceID + ":commands" }

type Bus struct {
	rdb *redis.Client
	log *slog.Logger
}

func NewBus(rdb *redis.Client, log *slog.Logger) *Bus { return &Bus{rdb: rdb, log: log} }

// Enqueue — imzolangan buyruqni navbatga qo'yadi va ulangan instance'ga signal beradi.
func (b *Bus) Enqueue(ctx context.Context, deviceID, signed string) error {
	pipe := b.rdb.TxPipeline()
	pipe.RPush(ctx, queueKey(deviceID), signed)
	pipe.Expire(ctx, queueKey(deviceID), TTL)
	pipe.Publish(ctx, channelPrefix+deviceID, "1")
	_, err := pipe.Exec(ctx)
	return err
}

// Drain — kompyuter navbatidagi barcha buyruqlarni oladi (va o'chiradi).
// O'qish va o'chirish bitta MULTI/EXEC ichida: orada qo'shilgan buyruq yo'qolmaydi va hech bir
// buyruq ikki marta olinmaydi. (`LPOP key count` Redis 6.2 dan bor, Debian 11 da esa 6.0.)
func (b *Bus) Drain(ctx context.Context, deviceID string) ([]string, error) {
	pipe := b.rdb.TxPipeline()
	items := pipe.LRange(ctx, queueKey(deviceID), 0, -1)
	pipe.Del(ctx, queueKey(deviceID))
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	return items.Val(), nil
}

// Listen — `commands:*` signallarini tinglaydi va har biri uchun onSignal(deviceID) chaqiradi.
// Redis uzilsa go-redis qayta ulanadi va obunani tiklaydi. ctx tugaganda qaytadi.
func (b *Bus) Listen(ctx context.Context, onSignal func(deviceID string)) {
	sub := b.rdb.PSubscribe(ctx, channelPrefix+"*")
	defer sub.Close()
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			onSignal(strings.TrimPrefix(msg.Channel, channelPrefix))
		}
	}
}
