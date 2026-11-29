-- 数据库结构更新迁移文件
-- 更新时间: 2025-07-13
-- 描述: 更新数据库表结构，添加新字段和索引

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ----------------------------
-- Table structure for assets
-- ----------------------------
DROP TABLE IF EXISTS `assets`;
CREATE TABLE `assets` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键，自增ID',
  `domain` varchar(255) DEFAULT NULL,
  `ip` varchar(45) NOT NULL,
  `tags` varchar(255) DEFAULT NULL,
  `hash` char(32) NOT NULL,
  `context` longtext,
  `status` tinyint DEFAULT '1',
  `create_time` datetime(3) DEFAULT NULL,
  `update_time` datetime(3) DEFAULT NULL,
  `country` varchar(255) DEFAULT NULL,
  `country_icon` varchar(50) DEFAULT NULL,
  `province` varchar(255) DEFAULT NULL,
  `country_en` varchar(255) DEFAULT NULL,
  `country_code` varchar(10) DEFAULT NULL,
  `ip_int` bigint unsigned GENERATED ALWAYS AS (inet_aton(`ip`)) STORED,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_assets_hash` (`hash`),
  KEY `idx_assets_create_time` (`create_time` DESC),
  KEY `idx_assets_update_time` (`update_time` DESC),
  KEY `idx_assets_ip` (`ip`),
  KEY `idx_assets_domain` (`domain`),
  KEY `idx_assets_status` (`status`),
  KEY `idx_assets_country_code` (`country_code`(8)),
  KEY `idx_assets_province` (`province`(16)),
  KEY `idx_country_time` (`country`,`create_time` DESC),
  KEY `idx_province_time` (`province`,`create_time` DESC),
  KEY `idx_status_create_time` (`status`,`create_time` DESC),
  KEY `idx_country_code_ip` (`country_code`,`ip`),
  KEY `idx_domain_ip` (`domain`,`ip`),
  KEY `idx_create_time_status` (`create_time`,`status`),
  KEY `idx_ip_int` (`ip_int`)
) ENGINE=InnoDB AUTO_INCREMENT=601466 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='资产表';

-- ----------------------------
-- Table structure for ssl_cert
-- ----------------------------
DROP TABLE IF EXISTS `ssl_cert`;
CREATE TABLE `ssl_cert` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键，自增ID',
  `ssl_cert` longtext NOT NULL COMMENT '完整SSL证书内容（PEM格式）',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='SSL证书信息表';

-- ----------------------------
-- Table structure for sslcert_assets
-- ----------------------------
DROP TABLE IF EXISTS `sslcert_assets`;
CREATE TABLE `sslcert_assets` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键，自增ID',
  `ssl_id` int NOT NULL COMMENT 'SSL证书ID，关联ssl_cert表',
  `assets_id` int NOT NULL COMMENT '资产ID，关联assets表',
  PRIMARY KEY (`id`),
  KEY `ssl_id` (`ssl_id`),
  KEY `assets_id` (`assets_id`),
  CONSTRAINT `sslcert_assets_ibfk_1` FOREIGN KEY (`ssl_id`) REFERENCES `ssl_cert` (`id`) ON DELETE CASCADE,
  CONSTRAINT `sslcert_assets_ibfk_2` FOREIGN KEY (`assets_id`) REFERENCES `assets` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='SSL证书与资产关联表';

-- ----------------------------
-- Table structure for vuln
-- ----------------------------
DROP TABLE IF EXISTS `vuln`;
CREATE TABLE `vuln` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键，自增ID',
  `name` varchar(255) NOT NULL COMMENT '漏洞名称',
  `description` longtext COMMENT '漏洞描述',
  `request` longtext COMMENT '请求包内容',
  `response` longtext COMMENT '响应包内容',
  `status` tinyint DEFAULT '1' COMMENT '漏洞状态：0=验证成功，1=验证中，2=验证失败',
  `risk` varchar(50) DEFAULT NULL COMMENT '风险等级（高、中、低）',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='漏洞信息表';

-- ----------------------------
-- Table structure for vuln_assets
-- ----------------------------
DROP TABLE IF EXISTS `vuln_assets`;
CREATE TABLE `vuln_assets` (
  `id` int NOT NULL AUTO_INCREMENT COMMENT '主键，自增ID',
  `vuln_id` int NOT NULL COMMENT '漏洞ID，关联vuln表',
  `assets_id` int NOT NULL COMMENT '资产ID，关联assets表',
  PRIMARY KEY (`id`),
  KEY `vuln_id` (`vuln_id`),
  KEY `assets_id` (`assets_id`),
  CONSTRAINT `vuln_assets_ibfk_1` FOREIGN KEY (`vuln_id`) REFERENCES `vuln` (`id`) ON DELETE CASCADE,
  CONSTRAINT `vuln_assets_ibfk_2` FOREIGN KEY (`assets_id`) REFERENCES `assets` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='漏洞与资产关联表';

SET FOREIGN_KEY_CHECKS = 1; 