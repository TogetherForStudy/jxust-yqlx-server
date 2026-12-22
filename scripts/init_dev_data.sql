-- ============================================================
-- 本地开发测试数据
-- 在 AutoMigrate 之后导入（表必须已存在）。
-- RBAC 角色/权限仍走 INIT_RBAC=true 或 scripts/init_rbac.sql，本脚本只绑 user_roles。
--
--   1. 启动一次 apiserver（建表 + 种子 RBAC）
--   2. docker exec -i gojxust-mysql mysql -uroot -proot gojxust < scripts/init_dev_data.sql
--
-- mock-wechat-login 用户（open_id 与代码里一致，重复登录会复用）：
--   basic / active / verified / operator / admin
-- 后台密码登录：
--   管理员  13800000001 / DevAdmin1
--   运营    13800000002 / DevOper1
-- 用户班级：25软件1班 / 2026-2027-1（课表走 kebiaoData 真实数据）
-- 空教室索引不在本文件，请另导：
--   kebiaoData/26271/insert_schedule_index.sql
--   kebiaoData/26271/insert_course_tables.sql
-- ============================================================

SET NAMES utf8mb4;

-- ---------- 学期配置 ----------
INSERT INTO `system_configs` (`key`, `value`, `value_type`, `description`, `created_at`, `updated_at`)
VALUES (
  'semesters',
  '{"semesters":[{"id":"2026-2027-1","startDate":"2026-08-31","weeks":20},{"id":"2025-2026-2","startDate":"2026-03-09","weeks":18}],"current":"2026-2027-1"}',
  'json',
  '学期日历（空教室/课表）',
  NOW(), NOW()
)
ON DUPLICATE KEY UPDATE
  `value` = VALUES(`value`),
  `value_type` = VALUES(`value_type`),
  `description` = VALUES(`description`),
  `updated_at` = NOW();

-- ---------- 页面静态图片（校历/毕业条件/教务/成绩单/地图） ----------
INSERT INTO `system_configs` (`key`, `value`, `value_type`, `description`, `created_at`, `updated_at`)
VALUES (
  'pageImages',
  '{"calendar":"d91cb006e6235791164ae4409d687d81f4ae46352c7dc6b69a284881134a1f5f.jpg","graduation":"87bd69e8a9fd9d315f57a216a44b715ef28014dbf7cb2241f4c4bd0a88855f10.jpg","jwxt":"27bd6938faeb2265e31efc702a7fe17e51e4a8ca6a0ec8f6da05a424015076d4.jpg","achieveprint":"336ab0625e36e9c23f9bfe7a7a81a45523f5bc6258be0b891b59b27e0f757a21.jpg","map":{"sjdy":"e308c65312c98e64ad402b4b17bd71b4407a67bd9eaf50c39e88ec7dc1335904.jpg","sjxy":"13e053f9717083f283b364d58b569e3fda7ed31bb6147bf9272c38184780b4c7.jpg","hqxq":"d41be68ba6875a988f9068a07c7e9cea334773005314a0dbc7869af3eb128d31.jpg","ncxq":"e3e797adbb2cbb1635bf4f8341b37a4c233b088305ca4478b380b7970668fdb2.jpg"}}',
  'json',
  '页面静态图片（校历/毕业条件/教务/成绩单/地图）',
  NOW(), NOW()
)
ON DUPLICATE KEY UPDATE
  `value` = VALUES(`value`),
  `value_type` = VALUES(`value_type`),
  `description` = VALUES(`description`),
  `updated_at` = NOW();

-- ---------- 用户（与 mock 登录 open_id 对齐） ----------
INSERT INTO `users` (
  `open_id`, `union_id`, `nickname`, `avatar`, `phone`, `password`,
  `student_id`, `real_name`, `college`, `major`, `class_id`,
  `role`, `status`, `points`, `pomodoro_count`, `created_at`, `updated_at`
) VALUES
(
  'mock_admin_openid_123456', 'mock_admin_unionid_123456', '测试管理员',
  'https://thirdwx.qlogo.cn/mmopen/vi_32/admin_avatar.png',
  '13800000001', '$2a$10$jcG8r6Q.KW0ej1Qv7GBePeNFDPwNGdowEbER7uNi.i49nOCKNyOnS',
  '2023000001', '测试管理员', '信息工程学院', '软件工程', '25软件1班',
  2, 1, 200, 8, NOW(), NOW()
),
(
  'mock_operator_openid_123456', 'mock_operator_unionid_123456', '测试运营',
  'https://thirdwx.qlogo.cn/mmopen/vi_32/operator_avatar.png',
  '13800000002', '$2a$10$bY4vY2djtVpTW080pbH.MeZRGui6NwETfm6OOqsvL0nqFnKEAh3Se',
  '2023000002', '测试运营', '信息工程学院', '软件工程', '25软件1班',
  3, 1, 80, 3, NOW(), NOW()
),
(
  'mock_basic_openid_789012', 'mock_basic_unionid_789012', '测试基本用户',
  'https://thirdwx.qlogo.cn/mmopen/vi_32/normal_avatar.png',
  NULL, NULL,
  '2023210101', '测试基本用户', '信息工程学院', '软件工程', '25软件1班',
  1, 1, 50, 2, NOW(), NOW()
),
(
  'mock_active_openid_345678', 'mock_active_unionid_345678', '测试活跃用户',
  'https://thirdwx.qlogo.cn/mmopen/vi_32/active_avatar.png',
  NULL, NULL,
  '2023210102', '测试活跃用户', '信息工程学院', '软件工程', '25软件1班',
  1, 1, 120, 12, NOW(), NOW()
),
(
  'mock_verified_openid_123456', 'mock_verified_unionid_123456', '测试认证用户',
  'https://thirdwx.qlogo.cn/mmopen/vi_32/verified_avatar.png',
  NULL, NULL,
  '2023210103', '测试认证用户', '信息工程学院', '软件工程', '25软件1班',
  1, 1, 30, 1, NOW(), NOW()
)
ON DUPLICATE KEY UPDATE
  `nickname` = VALUES(`nickname`),
  `phone` = COALESCE(`phone`, VALUES(`phone`)),
  `password` = COALESCE(NULLIF(`password`, ''), VALUES(`password`)),
  `class_id` = VALUES(`class_id`),
  `student_id` = VALUES(`student_id`),
  `real_name` = VALUES(`real_name`),
  `college` = VALUES(`college`),
  `major` = VALUES(`major`),
  `role` = VALUES(`role`),
  `points` = VALUES(`points`),
  `updated_at` = NOW();

-- 角色绑定（角色不存在时跳过）
INSERT INTO `user_roles` (`user_id`, `role_id`, `created_at`, `updated_at`)
SELECT u.id, r.id, NOW(), NOW()
FROM `users` u
JOIN `roles` r ON r.role_tag = 'user_basic'
WHERE u.open_id IN (
  'mock_admin_openid_123456',
  'mock_operator_openid_123456',
  'mock_basic_openid_789012',
  'mock_active_openid_345678',
  'mock_verified_openid_123456'
)
AND NOT EXISTS (
  SELECT 1 FROM `user_roles` ur
  WHERE ur.user_id = u.id AND ur.role_id = r.id AND ur.deleted_at IS NULL
);

INSERT INTO `user_roles` (`user_id`, `role_id`, `created_at`, `updated_at`)
SELECT u.id, r.id, NOW(), NOW()
FROM `users` u
JOIN `roles` r ON r.role_tag = 'admin'
WHERE u.open_id = 'mock_admin_openid_123456'
AND NOT EXISTS (
  SELECT 1 FROM `user_roles` ur
  WHERE ur.user_id = u.id AND ur.role_id = r.id AND ur.deleted_at IS NULL
);

INSERT INTO `user_roles` (`user_id`, `role_id`, `created_at`, `updated_at`)
SELECT u.id, r.id, NOW(), NOW()
FROM `users` u
JOIN `roles` r ON r.role_tag = 'operator'
WHERE u.open_id = 'mock_operator_openid_123456'
AND NOT EXISTS (
  SELECT 1 FROM `user_roles` ur
  WHERE ur.user_id = u.id AND ur.role_id = r.id AND ur.deleted_at IS NULL
);

INSERT INTO `user_roles` (`user_id`, `role_id`, `created_at`, `updated_at`)
SELECT u.id, r.id, NOW(), NOW()
FROM `users` u
JOIN `roles` r ON r.role_tag = 'user_active'
WHERE u.open_id = 'mock_active_openid_345678'
AND NOT EXISTS (
  SELECT 1 FROM `user_roles` ur
  WHERE ur.user_id = u.id AND ur.role_id = r.id AND ur.deleted_at IS NULL
);

INSERT INTO `user_roles` (`user_id`, `role_id`, `created_at`, `updated_at`)
SELECT u.id, r.id, NOW(), NOW()
FROM `users` u
JOIN `roles` r ON r.role_tag = 'user_verified'
WHERE u.open_id = 'mock_verified_openid_123456'
AND NOT EXISTS (
  SELECT 1 FROM `user_roles` ur
  WHERE ur.user_id = u.id AND ur.role_id = r.id AND ur.deleted_at IS NULL
);

-- 课表 / 空教室索引由 kebiaoData/26271 的 SQL 导入，不在此造假数据。

-- ---------- 挂科率 ----------
INSERT INTO `fail_rates` (`course_name`, `department`, `semester`, `fail_rate`, `created_at`, `updated_at`)
SELECT * FROM (
  SELECT '高等数学' AS course_name, '理学院' AS department, '2025-2026-1' AS semester, 18.5 AS fail_rate, NOW() AS created_at, NOW() AS updated_at
  UNION ALL SELECT '大学物理', '理学院', '2025-2026-1', 22.0, NOW(), NOW()
  UNION ALL SELECT '线性代数', '理学院', '2025-2026-1', 12.3, NOW(), NOW()
  UNION ALL SELECT 'Python程序设计', '信息工程学院', '2025-2026-1', 8.6, NOW(), NOW()
  UNION ALL SELECT '大学英语', '外国语学院', '2025-2026-1', 5.2, NOW(), NOW()
  UNION ALL SELECT '离散数学', '信息工程学院', '2025-2026-2', 15.0, NOW(), NOW()
) AS t
WHERE NOT EXISTS (
  SELECT 1 FROM `fail_rates` f
  WHERE f.course_name = t.course_name AND f.department = t.department AND f.semester = t.semester
);

-- ---------- 英雄榜 / 组织 ----------
INSERT INTO `heros` (`name`, `sort`, `is_show`, `created_at`, `updated_at`) VALUES
  ('一起学习项目组', 1, 1, NOW(), NOW()),
  ('信息工程学院学生会', 2, 1, NOW(), NOW()),
  ('隐藏赞助商', 99, 0, NOW(), NOW())
ON DUPLICATE KEY UPDATE
  `sort` = VALUES(`sort`),
  `is_show` = VALUES(`is_show`),
  `updated_at` = NOW();

INSERT INTO `organizations` (
  `name`, `organization_type`, `affiliation`, `campus`, `introduction`, `contact`, `created_at`, `updated_at`
)
SELECT * FROM (
  SELECT '校学生会' AS name, '学生组织' AS organization_type, '校团委' AS affiliation, '黄金校区' AS campus,
    '负责校园活动组织与学生权益。' AS introduction, 'stu@jxust.local' AS contact, NOW() AS created_at, NOW() AS updated_at
  UNION ALL SELECT '计算机协会', '社团', '信息工程学院', '黄金校区',
    '编程、算法、开源分享。', 'cs@jxust.local', NOW(), NOW()
  UNION ALL SELECT '三江校区青年志愿者协会', '学生组织', '校团委', '三江校区',
    '志愿服务与公益活动。', 'volunteer@jxust.local', NOW(), NOW()
) AS t
WHERE NOT EXISTS (SELECT 1 FROM `organizations` o WHERE o.name = t.name AND o.deleted_at IS NULL);

-- ---------- 教师评价（已通过，可被公开列表看到） ----------
INSERT INTO `teacher_reviews` (
  `user_id`, `teacher_name`, `course_name`, `campus`, `content`, `attitude`, `status`, `admin_note`, `created_at`, `updated_at`
)
SELECT u.id, t.teacher_name, t.course_name, t.campus, t.content, t.attitude, 2, t.admin_note, NOW(), NOW()
FROM `users` u
JOIN (
  SELECT '张伟' AS teacher_name, '高等数学' AS course_name, '黄金校区' AS campus,
    '讲课条理清楚，作业量适中，期末划重点。' AS content, 1 AS attitude, '本地种子' AS admin_note
  UNION ALL SELECT '王强', 'Python程序设计', '三江校区', '实验课很实在，建议提前装好环境。', 1, '本地种子'
  UNION ALL SELECT '赵敏', '大学物理', '黄金校区', '节奏偏快，课后一定要刷题。', 3, '本地种子'
) t
WHERE u.open_id = 'mock_basic_openid_789012'
AND NOT EXISTS (
  SELECT 1 FROM `teacher_reviews` r
  WHERE r.user_id = u.id AND r.teacher_name = t.teacher_name AND r.course_name = t.course_name AND r.deleted_at IS NULL
);

-- ---------- 通知 ----------
INSERT INTO `notification_categories` (`name`, `sort`, `is_active`, `created_at`, `updated_at`) VALUES
  ('教务', 1, 1, NOW(), NOW()),
  ('活动', 2, 1, NOW(), NOW()),
  ('系统', 3, 1, NOW(), NOW())
ON DUPLICATE KEY UPDATE
  `sort` = VALUES(`sort`),
  `is_active` = VALUES(`is_active`),
  `updated_at` = NOW();

INSERT INTO `notifications` (
  `title`, `content`, `publisher_id`, `publisher_type`, `categories`,
  `status`, `schedule`, `view_count`, `is_pinned`, `published_at`, `created_at`, `updated_at`
)
SELECT
  '本学期选课通知',
  '2026-2027-1 选课系统已开放，请在本周五前完成。',
  u.id, 1,
  JSON_ARRAY((SELECT id FROM `notification_categories` WHERE name = '教务')),
  3, NULL, 12, 1, NOW(), NOW(), NOW()
FROM `users` u
WHERE u.open_id = 'mock_admin_openid_123456'
AND NOT EXISTS (SELECT 1 FROM `notifications` n WHERE n.title = '本学期选课通知' AND n.deleted_at IS NULL);

INSERT INTO `notifications` (
  `title`, `content`, `publisher_id`, `publisher_type`, `categories`,
  `status`, `schedule`, `view_count`, `is_pinned`, `published_at`, `created_at`, `updated_at`
)
SELECT
  '黄金校区篮球赛报名',
  '东区篮球场周末开放训练，扫码报名。',
  u.id, 1,
  JSON_ARRAY((SELECT id FROM `notification_categories` WHERE name = '活动')),
  3, NULL, 4, 0, NOW(), NOW(), NOW()
FROM `users` u
WHERE u.open_id = 'mock_operator_openid_123456'
AND NOT EXISTS (SELECT 1 FROM `notifications` n WHERE n.title = '黄金校区篮球赛报名' AND n.deleted_at IS NULL);

-- ---------- 词典 / 刷题 ----------
INSERT INTO `dictionary` (`word`, `phonetic_uk`, `phonetic_us`, `trans`, `sentences`, `phrases`, `synos`, `rel_words`, `source`)
SELECT * FROM (
  SELECT 'campus' AS word, '/ˈkæmpəs/' AS phonetic_uk, '/ˈkæmpəs/' AS phonetic_us,
    '["n. 校园"]' AS trans, '["The campus is quiet in the morning."]' AS sentences,
    '["on campus"]' AS phrases, '[]' AS synos, '[]' AS rel_words, 'dev' AS source
  UNION ALL SELECT 'algorithm', '/ˈælɡərɪðəm/', '/ˈælɡərɪðəm/',
    '["n. 算法"]', '["This algorithm sorts the list in n log n time."]',
    '["sorting algorithm"]', '[]', '[]', 'dev'
  UNION ALL SELECT 'semester', '/sɪˈmestə(r)/', '/sɪˈmestər/',
    '["n. 学期"]', '["The new semester starts in September."]',
    '["fall semester"]', '[]', '[]', 'dev'
) AS t
WHERE NOT EXISTS (SELECT 1 FROM `dictionary` d WHERE d.word = t.word);

INSERT INTO `question_projects` (`name`, `description`, `version`, `sort`, `is_active`, `created_at`, `updated_at`)
SELECT '计算机二级真题', '本地开发用小题库', 1, 1, 1, NOW(), NOW()
FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM `question_projects` WHERE name = '计算机二级真题' AND deleted_at IS NULL);

INSERT INTO `questions` (`project_id`, `parent_id`, `type`, `title`, `options`, `answer`, `sort`, `is_active`, `created_at`, `updated_at`)
SELECT p.id, NULL, 1, '下列哪一项是稳定的排序算法？',
  '["冒泡排序","快速排序","堆排序","选择排序"]', '冒泡排序', 1, 1, NOW(), NOW()
FROM `question_projects` p
WHERE p.name = '计算机二级真题' AND p.deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM `questions` q WHERE q.project_id = p.id AND q.title = '下列哪一项是稳定的排序算法？' AND q.deleted_at IS NULL);

INSERT INTO `questions` (`project_id`, `parent_id`, `type`, `title`, `options`, `answer`, `sort`, `is_active`, `created_at`, `updated_at`)
SELECT p.id, NULL, 1, 'TCP 属于 OSI 哪一层？',
  '["物理层","网络层","传输层","应用层"]', '传输层', 2, 1, NOW(), NOW()
FROM `question_projects` p
WHERE p.name = '计算机二级真题' AND p.deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM `questions` q WHERE q.project_id = p.id AND q.title = 'TCP 属于 OSI 哪一层？' AND q.deleted_at IS NULL);

INSERT INTO `questions` (`project_id`, `parent_id`, `type`, `title`, `options`, `answer`, `sort`, `is_active`, `created_at`, `updated_at`)
SELECT p.id, NULL, 2, '简述什么是事务的 ACID。',
  NULL, '原子性、一致性、隔离性、持久性。', 3, 1, NOW(), NOW()
FROM `question_projects` p
WHERE p.name = '计算机二级真题' AND p.deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM `questions` q WHERE q.project_id = p.id AND q.title = '简述什么是事务的 ACID。' AND q.deleted_at IS NULL);

-- ---------- 资料分类（无文件，仅分类树） ----------
INSERT INTO `material_categories` (`name`, `parent_id`, `level`, `sort`, `created_at`)
SELECT '考试资料', 0, 1, 1, NOW()
FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM `material_categories` WHERE name = '考试资料' AND parent_id = 0);

INSERT INTO `material_categories` (`name`, `parent_id`, `level`, `sort`, `created_at`)
SELECT '四级真题', c.id, 2, 1, NOW()
FROM `material_categories` c
WHERE c.name = '考试资料' AND c.parent_id = 0
AND NOT EXISTS (SELECT 1 FROM `material_categories` WHERE name = '四级真题' AND parent_id = c.id);

-- ---------- 基本用户的倒数日 / 学习任务 / 积分流水 ----------
INSERT INTO `countdowns` (`user_id`, `title`, `description`, `target_date`, `created_at`, `updated_at`)
SELECT u.id, '四级考试', '记得带准考证', '2026-12-12', NOW(), NOW()
FROM `users` u
WHERE u.open_id = 'mock_basic_openid_789012'
AND NOT EXISTS (
  SELECT 1 FROM `countdowns` c WHERE c.user_id = u.id AND c.title = '四级考试' AND c.deleted_at IS NULL
);

INSERT INTO `study_tasks` (`user_id`, `title`, `description`, `due_date`, `priority`, `status`, `created_at`, `updated_at`)
SELECT u.id, '高等数学作业第3章', '课本 P88 1-8 题', DATE_ADD(NOW(), INTERVAL 3 DAY), 1, 1, NOW(), NOW()
FROM `users` u
WHERE u.open_id = 'mock_basic_openid_789012'
AND NOT EXISTS (
  SELECT 1 FROM `study_tasks` t WHERE t.user_id = u.id AND t.title = '高等数学作业第3章' AND t.deleted_at IS NULL
);

INSERT INTO `study_tasks` (`user_id`, `title`, `description`, `due_date`, `priority`, `status`, `completed_at`, `created_at`, `updated_at`)
SELECT u.id, '英语单词 50 个', 'Unit 2', DATE_SUB(NOW(), INTERVAL 1 DAY), 2, 2, NOW(), NOW(), NOW()
FROM `users` u
WHERE u.open_id = 'mock_basic_openid_789012'
AND NOT EXISTS (
  SELECT 1 FROM `study_tasks` t WHERE t.user_id = u.id AND t.title = '英语单词 50 个' AND t.deleted_at IS NULL
);

INSERT INTO `points_transactions` (`user_id`, `type`, `source`, `points`, `description`, `created_at`)
SELECT u.id, 1, 'admin_grant', 50, '本地开发种子积分', NOW()
FROM `users` u
WHERE u.open_id = 'mock_basic_openid_789012'
AND NOT EXISTS (
  SELECT 1 FROM `points_transactions` p
  WHERE p.user_id = u.id AND p.source = 'admin_grant' AND p.description = '本地开发种子积分'
);

SELECT 'dev seed done' AS status;
SELECT open_id, nickname, class_id, role, points FROM users
WHERE open_id LIKE 'mock_%' ORDER BY id;
