#!/bin/bash

# Ubuntu Server Chrome安装脚本
# 用于支持headless截图功能

echo "开始安装Chrome for Ubuntu Server..."

# 更新包列表
sudo apt-get update

# 安装依赖
sudo apt-get install -y wget gnupg2 ca-certificates

# 添加Google Chrome仓库
wget -q -O - https://dl.google.com/linux/linux_signing_key.pub | sudo apt-key add -
echo "deb [arch=amd64] http://dl.google.com/linux/chrome/deb/ stable main" | sudo tee /etc/apt/sources.list.d/google-chrome.list

# 更新包列表
sudo apt-get update

# 安装Google Chrome
sudo apt-get install -y google-chrome-stable

# 验证安装
echo "Chrome版本信息："
google-chrome --version

# 测试headless模式
echo "测试headless模式..."
google-chrome --headless --disable-gpu --no-sandbox --screenshot=/tmp/test.png https://www.google.com

if [ -f /tmp/test.png ]; then
    echo "✅ Chrome headless模式测试成功！"
    rm /tmp/test.png
else
    echo "❌ Chrome headless模式测试失败"
fi

echo "安装完成！" 