-- 停止旧版 Go API 并备份站点数据库后，在客户端选中原来应用 023/024 的库再执行。
-- SELECT DATABASE() 用于核对目标。未选库时，先在同一会话执行 USE `实际库名`。
-- DROP TABLE 会永久删除小镇存档、私聊、统一模型配置、密钥和调用记录。
-- 022 的自动发文表、任务和已发表文章保留。此脚本可以重复执行。
SELECT DATABASE() AS rollback_database;

-- 修改旧发文 API 地址时会在 aiArticleModel 中替换 Key。若存在自定义地址，
-- 清除该 Key，避免还原后的固定 DeepSeek 接口使用它。请在后台重新填写原 DeepSeek Key。
SET @yns_town_rollback_key_sql = IF(
    (SELECT COUNT(*) FROM information_schema.TABLES
     WHERE TABLE_SCHEMA = DATABASE()
       AND LOWER(TABLE_NAME) IN ('aiarticlemodel', 'ailegacyarticleendpoint')) = 2,
    'UPDATE `aiArticleModel` AS m JOIN `aiLegacyArticleEndpoint` AS e ON e.ID = m.ID
     SET m.KEY_CIPHERTEXT = NULL
     WHERE m.ID = 1 AND m.KEY_CIPHERTEXT IS NOT NULL
       AND BINARY e.ENDPOINT <> ''https://api.deepseek.com/chat/completions''',
    'DO 0'
);
PREPARE yns_town_rollback_key FROM @yns_town_rollback_key_sql;
EXECUTE yns_town_rollback_key;
DEALLOCATE PREPARE yns_town_rollback_key;
SET @yns_town_rollback_key_sql = NULL;

DROP TABLE IF EXISTS
    `aiTownConversationBudget`,
    `aiTownConversation`,
    `aiTownProposal`,
    `aiTownClaim`,
    `aiTownFollow`,
    `aiTownParticipant`,
    `aiTownUsage`,
    `aiTownEvent`,
    `aiTownWorld`,
    `aiModelLease`,
    `aiModelBinding`,
    `aiModelUsage`,
    `aiModelProfile`,
    `aiModelProvider`,
    `aiLegacyArticlePricing`,
    `aiLegacyArticleEndpoint`;
