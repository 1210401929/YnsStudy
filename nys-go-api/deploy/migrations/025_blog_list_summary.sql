-- 在升级 Go 服务前执行。NULL 表示尚未生成，空字符串表示没有文字或图片。
-- 执行后重启 Go 服务即可分批补齐旧文章。可重复执行。
SET @summary_sql = IF(
    EXISTS(SELECT 1 FROM information_schema.columns
           WHERE table_schema = DATABASE() AND LOWER(table_name) = 'bloginfo' AND UPPER(column_name) = 'LIST_EXCERPT'),
    'SELECT 1',
    'ALTER TABLE blogInfo ADD COLUMN LIST_EXCERPT TEXT CHARACTER SET utf8mb4 NULL'
);
PREPARE summary_stmt FROM @summary_sql;
EXECUTE summary_stmt;
DEALLOCATE PREPARE summary_stmt;

SET @summary_sql = IF(
    EXISTS(SELECT 1 FROM information_schema.columns
           WHERE table_schema = DATABASE() AND LOWER(table_name) = 'bloginfo' AND UPPER(column_name) = 'LIST_FIRST_IMAGE'),
    'SELECT 1',
    'ALTER TABLE blogInfo ADD COLUMN LIST_FIRST_IMAGE MEDIUMTEXT CHARACTER SET utf8mb4 NULL'
);
PREPARE summary_stmt FROM @summary_sql;
EXECUTE summary_stmt;
DEALLOCATE PREPARE summary_stmt;
