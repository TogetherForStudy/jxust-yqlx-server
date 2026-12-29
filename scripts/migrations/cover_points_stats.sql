-- 存量库扩展原索引，保留按来源和时间查询的前缀，积分汇总可直接读取索引。
SET @points_index_columns = (
    SELECT GROUP_CONCAT(column_name ORDER BY seq_in_index)
    FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 'points_transactions'
      AND index_name = 'idx_points_transactions_user_type_source_created'
);
SET @points_ddl = IF(
    @points_index_columns = 'user_id,type,source,created_at',
    'ALTER TABLE points_transactions
        DROP INDEX idx_points_transactions_user_type_source_created,
        ADD INDEX idx_points_transactions_user_type_source_created (user_id, type, source, created_at, points),
        ALGORITHM=INPLACE, LOCK=NONE',
    'SELECT @points_index_columns AS existing_columns'
);
PREPARE points_stmt FROM @points_ddl;
EXECUTE points_stmt;
DEALLOCATE PREPARE points_stmt;
