#!/bin/bash

echo "Installing Chrome for Ubuntu Server..."

sudo apt-get update

sudo apt-get install -y wget gnupg2 ca-certificates

wget -q -O - https://dl.google.com/linux/linux_signing_key.pub | sudo apt-key add -
echo "deb [arch=amd64] http://dl.google.com/linux/chrome/deb/ stable main" | sudo tee /etc/apt/sources.list.d/google-chrome.list

sudo apt-get update

sudo apt-get install -y google-chrome-stable

echo "Chrome version:"
google-chrome --version

echo "Testing headless mode..."
google-chrome --headless --disable-gpu --no-sandbox --screenshot=/tmp/test.png https://www.google.com

if [ -f /tmp/test.png ]; then
    echo "Chrome headless mode works."
    rm /tmp/test.png
else
    echo "Chrome headless mode test failed"
fi

echo "Done." 
