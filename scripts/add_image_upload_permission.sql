-- 正式环境 INIT_RBAC=false，只追加图片上传权限，不重建角色绑定。
-- 必须用 utf8mb4 导入，否则中文 name/description 会二次编码：
--   mysql --default-character-set=utf8mb4 ... < this.sql
-- 立刻生效可：
--   redis-cli --scan --pattern 'rbac:user:*:permissions' | xargs -r redis-cli DEL

INSERT INTO `permissions` (`permission_tag`, `name`, `description`, `created_at`, `updated_at`)
VALUES ('image.upload', '图片上传', '运营与管理员上传本地 CDN 图片', NOW(), NOW())
ON DUPLICATE KEY UPDATE
    `name` = VALUES(`name`),
    `description` = VALUES(`description`),
    `updated_at` = NOW();

INSERT INTO `role_permissions` (`role_id`, `permission_id`, `created_at`, `updated_at`)
SELECT r.`id`, p.`id`, NOW(), NOW()
FROM `roles` r
JOIN `permissions` p ON p.`permission_tag` = 'image.upload'
WHERE r.`role_tag` IN ('operator', 'admin')
  AND NOT EXISTS (
      SELECT 1
      FROM `role_permissions` rp
      WHERE rp.`role_id` = r.`id` AND rp.`permission_id` = p.`id`
  );
