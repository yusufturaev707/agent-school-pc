-- FAQAT sqlc uchun (bazada bajarilmaydi): TimescaleDB funksiyalarining imzolari.
-- sqlc so'rovlardagi turlarni aniqlashi uchun ularni "ko'rishi" kerak.
-- Haqiqiy funksiyalarni `CREATE EXTENSION timescaledb` yaratadi (migrations/00002).

CREATE FUNCTION time_bucket(bucket_width interval, ts timestamptz) RETURNS timestamptz
    LANGUAGE sql AS 'SELECT ts';
CREATE FUNCTION time_bucket(bucket_width interval, ts timestamptz, timezone text) RETURNS timestamptz
    LANGUAGE sql AS 'SELECT ts';
CREATE FUNCTION create_hypertable(relation regclass, time_column_name name, chunk_time_interval interval) RETURNS void
    LANGUAGE sql AS 'SELECT';
CREATE FUNCTION add_continuous_aggregate_policy(continuous_aggregate regclass, start_offset interval, end_offset interval, schedule_interval interval) RETURNS integer
    LANGUAGE sql AS 'SELECT 1';
CREATE FUNCTION add_compression_policy(hypertable regclass, compress_after interval) RETURNS integer
    LANGUAGE sql AS 'SELECT 1';
CREATE FUNCTION add_retention_policy(relation regclass, drop_after interval) RETURNS integer
    LANGUAGE sql AS 'SELECT 1';
