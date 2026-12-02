-- 僅限本機開發：建 activity 庫並授權給 docker 的 MYSQL_USER。
CREATE DATABASE IF NOT EXISTS `activity` DEFAULT CHARACTER SET utf8mb4;

GRANT ALL ON `activity`.* TO 'adminauth'@'%';
