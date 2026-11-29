# 数据库初始化说明

## 概述

本项目使用Go语言和GORM框架，支持自动数据库初始化功能。系统会在启动时自动检测数据库状态，如果发现新数据库或表结构不完整，会自动创建所需的表结构和索引。

## 数据库结构

### 主要表结构

#### 1. assets（资产表）
- **id**: 主键，自增ID
- **domain**: 域名（varchar(255)）
- **ip**: IP地址（varchar(45)，NOT NULL）
- **tags**: 标签（varchar(255)）
- **hash**: 唯一哈希值（char(32)，UNIQUE）
- **context**: 上下文信息（longtext）
- **status**: 状态（tinyint，默认1）
- **create_time**: 创建时间（datetime(3)）
- **update_time**: 更新时间（datetime(3)）
- **country**: 国家（varchar(255)）
- **country_icon**: 国家图标（varchar(50)）
- **province**: 省份（varchar(255)）
- **country_en**: 英文国家名（varchar(255)）
- **country_code**: 国家代码（varchar(10)）
- **ip_int**: IP地址整数形式（bigint unsigned，生成列）

#### 2. ssl_cert（SSL证书表）
- **id**: 主键，自增ID
- **ssl_cert**: 完整SSL证书内容（longtext，PEM格式）

#### 3. sslcert_assets（SSL证书与资产关联表）
- **id**: 主键，自增ID
- **ssl_id**: SSL证书ID（外键）
- **assets_id**: 资产ID（外键）

#### 4. vuln（漏洞表）
- **id**: 主键，自增ID
- **name**: 漏洞名称（varchar(255)）
- **description**: 漏洞描述（longtext）
- **request**: 请求包内容（longtext）
- **response**: 响应包内容（longtext）
- **status**: 漏洞状态（tinyint，默认1）
- **risk**: 风险等级（varchar(50)）

#### 5. vuln_assets（漏洞与资产关联表）
- **id**: 主键，自增ID
- **vuln_id**: 漏洞ID（外键）
- **assets_id**: 资产ID（外键）

## 索引结构

### assets表索引
- **主键索引**: `id`
- **唯一索引**: `idx_assets_hash` (hash)
- **单列索引**:
  - `idx_assets_create_time` (create_time DESC)
  - `idx_assets_update_time` (update_time DESC)
  - `idx_assets_ip` (ip)
  - `idx_assets_domain` (domain)
  - `idx_assets_status` (status)
  - `idx_assets_country_code` (country_code(8))
  - `idx_assets_province` (province(16))
  - `idx_ip_int` (ip_int)
- **复合索引**:
  - `idx_country_time` (country, create_time DESC)
  - `idx_province_time` (province, create_time DESC)
  - `idx_status_create_time` (status, create_time DESC)
  - `idx_country_code_ip` (country_code, ip)
  - `idx_domain_ip` (domain, ip)
  - `idx_create_time_status` (create_time, status)

## 初始化流程

### 1. 自动检测
系统启动时会自动检测：
- 数据库连接是否正常
- assets表是否存在
- 表结构是否完整

### 2. 自动初始化
如果检测到需要初始化，系统会：
1. 设置数据库字符集为utf8mb4
2. 关闭外键检查
3. 使用GORM AutoMigrate创建表结构
4. 创建自定义索引
5. 创建ip_int生成列（如果不存在）
6. 重新开启外键检查

### 3. 索引创建策略
- 先检查索引是否存在
- 只创建不存在的索引
- 支持复合索引和降序索引

## 特殊字段说明

### ip_int生成列
- 类型：`bigint unsigned`
- 生成规则：`GENERATED ALWAYS AS (INET_ATON(ip)) STORED`
- 用途：将IP地址转换为整数形式，便于范围查询和排序
- 管理：由MySQL自动维护，GORM不直接管理此字段

## 迁移文件

项目包含完整的SQL迁移文件：
- `migrations/002_update_database_structure.sql`: 完整的数据库结构定义

## 注意事项

1. **字符集**: 所有表使用utf8mb4字符集和utf8mb4_0900_ai_ci排序规则
2. **外键约束**: 关联表使用CASCADE删除策略
3. **索引优化**: 针对常用查询场景优化了索引结构
4. **生成列**: ip_int字段由MySQL自动维护，无需手动更新
5. **兼容性**: 支持MySQL 8.0及以上版本

## 故障排除

### 常见问题

1. **索引创建失败**
   - 检查MySQL版本是否支持相关语法
   - 确认数据库用户有创建索引的权限

2. **生成列创建失败**
   - 确认MySQL版本支持生成列功能
   - 检查INET_ATON函数是否可用

3. **字符集问题**
   - 确认数据库支持utf8mb4字符集
   - 检查连接字符串中的字符集设置

### 手动初始化

如果需要手动初始化数据库，可以：
1. 直接执行`migrations/002_update_database_structure.sql`文件
2. 或者删除现有表，让系统自动重新初始化

## 版本历史

- **v2.0**: 添加ip_int生成列和复合索引优化
- **v1.0**: 基础表结构和索引 