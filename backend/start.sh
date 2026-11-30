#!/bin/bash

echo "Starting the NextAssets backend..."

# check that the frontend files exist
if [ ! -f "./dict/index.html" ]; then
    echo "Error: frontend files not found."
    echo "Make sure dict/index.html exists."
    exit 1
fi

if [ ! -d "./dict/assets" ]; then
    echo "Error: frontend asset directory not found."
    echo "Make sure the dict/assets directory exists."
    exit 1
fi

echo "Frontend files OK"
echo "Frontend directory: ./dict/"
echo "The server will start on http://localhost:8080"

# start the backend
go run main.go 