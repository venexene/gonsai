-- 1. Сначала удаляем триггеры (зависят от таблиц)
DROP TRIGGER IF EXISTS comments_au;
DROP TRIGGER IF EXISTS comments_ad;
DROP TRIGGER IF EXISTS comments_ai;


DROP INDEX IF EXISTS idx_comments_created_at;
DROP INDEX IF EXISTS idx_comments_parent_id;

DROP TABLE IF EXISTS comments;