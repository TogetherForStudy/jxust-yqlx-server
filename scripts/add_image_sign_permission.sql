-- 正式环境 INIT_RBAC=false：追加本地图 _ims 签发权限（与 oss.token.get 分开）
-- 必须用 utf8mb4 导入，否则中文 name/description 会二次编码：
--   mysql --default-character-set=utf8mb4 ... < this.sql
-- 立刻生效可清 RBAC 缓存：
--   redis-cli --scan --pattern 'rbac:user:*:permissions' | xargs -r redis-cli DEL

INSERT INTO `permissions` (`permission_tag`, `name`, `description`, `created_at`, `updated_at`)
VALUES ('image.sign', '签发本地图片签名', '本地图 _ims 防盗链', NOW(), NOW())
ON DUPLICATE KEY UPDATE
    `name` = VALUES(`name`),
    `description` = VALUES(`description`),
    `updated_at` = NOW();

INSERT INTO `role_permissions` (`role_id`, `permission_id`, `created_at`, `updated_at`)
SELECT r.`id`, p.`id`, NOW(), NOW()
FROM `roles` r
JOIN `permissions` p ON p.`permission_tag` = 'image.sign'
WHERE r.`role_tag` IN ('user_basic', 'operator', 'admin')
  AND NOT EXISTS (
      SELECT 1
      FROM `role_permissions` rp
      WHERE rp.`role_id` = r.`id` AND rp.`permission_id` = p.`id`
  );
