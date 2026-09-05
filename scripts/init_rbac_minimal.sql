-- ============================================================
-- RBAC 快速初始化脚本（测试用）
-- 最小化版本：仅创建E2E测试必需的角色和基本权限
-- ============================================================

-- 插入核心角色
INSERT IGNORE INTO `roles` (`role_tag`, `name`, `description`, `created_at`, `updated_at`) VALUES
('user_basic', '基本用户', '默认角色', NOW(), NOW()),
('admin', '管理', '管理', NOW(), NOW());

-- 插入核心权限（基础用户必需）
INSERT IGNORE INTO `permissions` (`permission_tag`, `name`, `description`, `created_at`, `updated_at`) VALUES
('user.get', '用户资料查看', '', NOW(), NOW()),
('user.update', '用户资料修改', '', NOW(), NOW()),
('review.create', '发布点评', '', NOW(), NOW()),
('coursetable.get', '查看课表', '', NOW(), NOW()),
('coursetable.manage', '课表管理', '', NOW(), NOW()),
('schedule.emptyclassroom', '空教室查询', '', NOW(), NOW()),
('schedule.teacherlocation', '老师在哪', '', NOW(), NOW()),
('schedule.auditcourse', '蹭课查询', '', NOW(), NOW()),
('pomodoro', '番茄钟', '', NOW(), NOW()),
('dictionary', '每日一词', '', NOW(), NOW()),
('statistic.get', '统计查看', '', NOW(), NOW()),
('organization.get', '组织查询', '', NOW(), NOW()),
('organization.manage', '组织管理', '', NOW(), NOW()),
('notification.get.admin', '通知后台查看', '', NOW(), NOW()),
('failrate.manage', '挂科率管理', '', NOW(), NOW()),
('statistic.manage', '后台统计管理', '', NOW(), NOW()),
('question.project.manage', '题库项目管理', '', NOW(), NOW()),
('question.manage', '题目管理', '', NOW(), NOW());

-- 旧的 schedule.query 已拆成三个独立权限
DELETE FROM `role_permissions` WHERE `permission_id` IN (
    SELECT `id` FROM `permissions` WHERE `permission_tag` = 'schedule.query'
);
DELETE FROM `permissions` WHERE `permission_tag` = 'schedule.query';

-- 绑定基础用户权限
INSERT IGNORE INTO `role_permissions` (`role_id`, `permission_id`, `created_at`, `updated_at`)
SELECT 
    (SELECT `id` FROM `roles` WHERE `role_tag` = 'user_basic') as role_id,
    `id` as permission_id,
    NOW() as created_at,
    NOW() as updated_at
FROM `permissions`
WHERE `permission_tag` IN ('user.get', 'user.update', 'review.create', 'coursetable.get', 'schedule.emptyclassroom', 'schedule.teacherlocation', 'schedule.auditcourse', 'pomodoro', 'dictionary', 'statistic.get', 'organization.get');

-- 验证初始化结果
SELECT 'RBAC初始化完成' as status;
SELECT role_tag, name FROM roles WHERE role_tag IN ('user_basic', 'admin');
