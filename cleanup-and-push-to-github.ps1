# Cleanup and Push to GitHub Script
# Run this script to clean up large files and push to GitHub

Write-Host "======================================" -ForegroundColor Cyan
Write-Host "MedoDPI - Cleanup and GitHub Push" -ForegroundColor Cyan
Write-Host "======================================`n" -ForegroundColor Cyan

# Step 1: Show current size
Write-Host "STEP 1: Checking current folder size..." -ForegroundColor Yellow
$totalSize = (Get-ChildItem -Recurse -File | Measure-Object -Property Length -Sum).Sum
$totalSizeGB = [math]::Round($totalSize / 1GB, 2)
Write-Host "Current size: $totalSizeGB GB`n" -ForegroundColor Green

# Step 2: Ask user if they want to delete cache folders
Write-Host "STEP 2: Clean up cache folders (safe to delete)" -ForegroundColor Yellow
Write-Host "This will delete:"
Write-Host "  - .cache/ (7 GB)"
Write-Host "  - .gocache-debug/ (1 GB)"
Write-Host "  - .gomodcache-debug/ (500 MB)"
Write-Host "  - bin/ (200 MB)"
Write-Host ""
$cleanup = Read-Host "Do you want to delete these? (y/n)"

if ($cleanup -eq 'y') {
    Write-Host "Deleting cache folders..." -ForegroundColor Green
    
    if (Test-Path ".cache") { 
        Remove-Item ".cache" -Recurse -Force
        Write-Host "✓ Deleted .cache/" -ForegroundColor Green
    }
    
    if (Test-Path ".gocache-debug") { 
        Remove-Item ".gocache-debug" -Recurse -Force
        Write-Host "✓ Deleted .gocache-debug/" -ForegroundColor Green
    }
    
    if (Test-Path ".gomodcache-debug") { 
        Remove-Item ".gomodcache-debug" -Recurse -Force
        Write-Host "✓ Deleted .gomodcache-debug/" -ForegroundColor Green
    }
    
    if (Test-Path "bin") { 
        Remove-Item "bin" -Recurse -Force
        Write-Host "✓ Deleted bin/" -ForegroundColor Green
    }
    
    # Show new size
    $newSize = (Get-ChildItem -Recurse -File | Measure-Object -Property Length -Sum).Sum
    $newSizeGB = [math]::Round($newSize / 1GB, 2)
    Write-Host "`nNew size: $newSizeGB GB (saved $($totalSizeGB - $newSizeGB) GB!)" -ForegroundColor Cyan
} else {
    Write-Host "Skipping cleanup..." -ForegroundColor Yellow
}

# Step 3: Initialize Git
Write-Host "`nSTEP 3: Initialize Git repository" -ForegroundColor Yellow
if (!(Test-Path ".git")) {
    git init
    Write-Host "✓ Git initialized" -ForegroundColor Green
} else {
    Write-Host "✓ Git already initialized" -ForegroundColor Green
}

# Step 4: Add remote
Write-Host "`nSTEP 4: Add GitHub remote" -ForegroundColor Yellow
Write-Host "Have you created a repository on GitHub? (https://github.com/new)" -ForegroundColor Cyan
$repoUrl = Read-Host "Enter your repository URL (or press Enter to skip)"

if ($repoUrl -ne "") {
    git remote remove origin 2>$null
    git remote add origin $repoUrl
    Write-Host "✓ Remote added: $repoUrl" -ForegroundColor Green
}

# Step 5: Check what will be added
Write-Host "`nSTEP 5: Checking files to be added..." -ForegroundColor Yellow
git add --dry-run .
$fileCount = (git add --dry-run . | Measure-Object).Count
Write-Host "Files to be added: $fileCount" -ForegroundColor Cyan

# Step 6: Add and commit
Write-Host "`nSTEP 6: Add and commit files" -ForegroundColor Yellow
$commit = Read-Host "Ready to commit? (y/n)"

if ($commit -eq 'y') {
    git add .
    git commit -m "Initial commit: MedoDPI source code and documentation"
    Write-Host "✓ Files committed" -ForegroundColor Green
    
    # Step 7: Push
    Write-Host "`nSTEP 7: Push to GitHub" -ForegroundColor Yellow
    $push = Read-Host "Ready to push to GitHub? (y/n)"
    
    if ($push -eq 'y') {
        git branch -M main
        git push -u origin main
        Write-Host "✓ Pushed to GitHub!" -ForegroundColor Green
    }
}

Write-Host "`n======================================" -ForegroundColor Cyan
Write-Host "Done! Check SIZE-ANALYSIS-AND-GITHUB-GUIDE.md for more info" -ForegroundColor Cyan
Write-Host "======================================" -ForegroundColor Cyan
