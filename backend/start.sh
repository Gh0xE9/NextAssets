#!/bin/bash

echo "🚀 启动 NextAssets 后端服务..."

# 检查前端文件是否存在
if [ ! -f "./dict/index.html" ]; then
    echo "❌ 错误：前端文件不存在！"
    echo "请确保 dict/index.html 文件存在"
    exit 1
fi

if [ ! -d "./dict/assets" ]; then
    echo "❌ 错误：前端资源目录不存在！"
    echo "请确保 dict/assets 目录存在"
    exit 1
fi

echo "✅ 前端文件检查通过"
echo "📁 前端文件目录: ./dict/"
echo "🌐 服务器将在 http://localhost:8080 启动"

# 启动后端服务
go run main.go 