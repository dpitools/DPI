# Cleanup and Push to GitHub Script
# This script cleans cache folders and helps push to GitHub

Write-Host "=== Step 1: Cleaning Cache Folders ===" -ForegroundColor Cyan

$cacheFolders = @(
    ".cache",
    ".gocache-debug", 
    ".gomodcache-debug"
)

foreach ($folder in $cacheFolders) {
    $path = Join-Path $PSScriptRoot $folder
    if (Test-Path $path) {
        $size = (Get-ChildItem -Path $path -Recurse -File -ErrorAction SilentlyContinue | Measure-Object -Property Length -Sum).Sum
        $sizeMB = [math]::Round($size/1MB, 2)
        Write-Host "Deleting $folder ($sizeMB MB)..." -ForegroundColor Yellow
        Remove-Item -Path $path -Recurse -Force -ErrorAction SilentlyContinue
        Write-Host "✓ Deleted $folder" -ForegroundColor Green
    } else {
        Write-Host "⊘ $folder not found (already clean)" -ForegroundColor Gray
    }
}

Write-Host "`n=== Step 2: Initialize Git Repository ===" -ForegroundColor Cyan

# Check if git is initialized
if (-not (Test-Path ".git")) {
    Write-Host "Initializing Git repository..." -ForegroundColor Yellow
    git init
    Write-Host "✓ Git initialized" -ForegroundColor Green
} else {
    Write-Host "✓ Git already initialized" -ForegroundColor Green
}

Write-Host "`n=== Step 3: Add Files ===" -ForegroundColor Cyan
Write-Host "Adding files (respecting .gitignore)..." -ForegroundColor Yellow
git add .

Write-Host "`n=== Files to be committed: ===" -ForegroundColor Cyan
git status --short

Write-Host "`n=== Step 4: Create Commit ===" -ForegroundColor Cyan
$commitMessage = Read-Host "Enter commit message (press Enter for default)"
if ([string]::IsNullOrWhiteSpace($commitMessage)) {
    $commitMessage = "Initial commit: Anti-DPI application"
}

git commit -m $commitMessage
Write-Host "✓ Commit created" -ForegroundColor Green

Write-Host "`n=== Step 5: Add Remote and Push ===" -ForegroundColor Cyan
Write-Host @"

Next steps:
1. Create a new repository on GitHub: https://github.com/new
2. Copy your repository URL (e.g., https://github.com/username/repo.git)
3. Run these commands:

   git remote add origin YOUR_GITHUB_URL
   git branch -M main
   git push -u origin main

"@ -ForegroundColor White

Write-Host "`n=== Summary ===" -ForegroundColor Cyan
Write-Host "✓ Caches cleaned" -ForegroundColor Green
Write-Host "✓ Git initialized" -ForegroundColor Green  
Write-Host "✓ Files committed" -ForegroundColor Green
Write-Host "⚠ Ready to push to GitHub (follow instructions above)" -ForegroundColor Yellow
