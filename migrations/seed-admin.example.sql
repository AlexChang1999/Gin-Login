-- 正式環境請自己產生 bcrypt 雜湊再填入，不要把真實雜湊提交進 repo。
USE `activity`;

INSERT INTO `admin_account` (`account`, `password_hash`, `status`) VALUES
('admin01', '$2a$10$35D4s7XCdYm0Wc9qVNcX7eQyONiMwNhX9A.WXUtbpLX.wAm8YwERa', 1)
ON DUPLICATE KEY UPDATE `password_hash` = VALUES(`password_hash`), `status` = VALUES(`status`);
