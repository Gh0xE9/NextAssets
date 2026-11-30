#!/bin/bash

# Chrome installer for Ubuntu Server
# needed for headless screenshots

echo "Installing Chrome for Ubuntu Server..."

# update package lists
sudo apt-get update

# install dependencies
sudo apt-get install -y wget gnupg2 ca-certificates

# add the Google Chrome repository
wget -q -O - https://dl.google.com/linux/linux_signing_key.pub | sudo apt-key add -
echo "deb [arch=amd64] http://dl.google.com/linux/chrome/deb/ stable main" | sudo tee /etc/apt/sources.list.d/google-chrome.list

# update package lists
sudo apt-get update

# install Google Chrome
sudo apt-get install -y google-chrome-stable

# verify
echo "Chrome version:"
google-chrome --version

# test headless mode
echo "Testing headless mode..."
google-chrome --headless --disable-gpu --no-sandbox --screenshot=/tmp/test.png https://www.google.com

if [ -f /tmp/test.png ]; then
    echo "Chrome headless mode works."
    rm /tmp/test.png
else
    echo "Chrome headless mode test failed"
fi

echo "Done." 