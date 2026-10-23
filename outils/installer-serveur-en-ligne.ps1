# Installation du serveur en ligne kassMedical+ sur le VPS Windows.
#
# À lancer sur le VPS, dans PowerShell ouvert « en tant qu'administrateur » :
#   powershell -ExecutionPolicy Bypass -File installer-serveur-en-ligne.ps1
# Pour un autre port que 8443 :
#   powershell -ExecutionPolicy Bypass -File installer-serveur-en-ligne.ps1 -Port 9443
#
# Le script télécharge la dernière version de kassMedical+, vérifie que le
# port est libre (le VPS héberge d'autres sites), puis installe le serveur
# en ligne comme service Windows. Il ne touche à aucun autre programme.

param([int]$Port = 8443)

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

function Arreter($message) {
    Write-Host ""
    Write-Host $message -ForegroundColor Red
    Read-Host "Appuyez sur Entrée pour fermer"
    exit 1
}

Write-Host "Installation du serveur en ligne kassMedical+ (port $Port)" -ForegroundColor Cyan

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) {
    Arreter "Ouvrez PowerShell avec un clic droit > « Exécuter en tant qu'administrateur », puis relancez ce script."
}

# Le port doit être libre, sauf s'il est déjà tenu par kassMedical+ en ligne
# (réinstallation ou mise à jour : les données sont gardées).
$occupe = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue
if ($occupe) {
    $programme = (Get-Process -Id $occupe[0].OwningProcess -ErrorAction SilentlyContinue).Path
    if ($programme -notlike '*kassMedical+ en ligne*') {
        Arreter "Le port $Port est déjà utilisé par : $programme`nChoisissez un autre port, par exemple : -Port 9443"
    }
}

$dossier = Join-Path $env:TEMP 'kassmedical-installation'
New-Item -ItemType Directory -Force -Path $dossier | Out-Null
$exe = Join-Path $dossier 'kassmedical.exe'
Write-Host "  - Téléchargement de la dernière version…"
try {
    Invoke-WebRequest -UseBasicParsing -Uri 'https://github.com/christiankass/kassmedical-versions/releases/latest/download/kassmedical.exe' -OutFile $exe
} catch {
    Arreter "Téléchargement impossible : $($_.Exception.Message)"
}
Unblock-File $exe

# kassmedical.exe fait l'installation : service, certificat HTTPS, pare-feu.
& $exe -installer-en-ligne -port $Port

$service = Get-Service 'kassmedical-en-ligne' -ErrorAction SilentlyContinue
if (-not $service -or $service.Status -ne 'Running') {
    Arreter "Le service ne tourne pas. Envoyez à Claude le contenu de : $env:ProgramData\kassMedical+ en ligne\journal-serveur.txt"
}

$ip = $null
try { $ip = (Invoke-RestMethod -UseBasicParsing -TimeoutSec 10 -Uri 'https://api.ipify.org').Trim() } catch { }
if (-not $ip) { $ip = '<adresse IP du VPS>' }
$resume = Get-Content "$env:ProgramData\kassMedical+ en ligne\installation.txt" -Raw
$empreinte = [regex]::Match($resume, '[0-9a-f]{32}').Value

Write-Host ""
Write-Host "=============================================================" -ForegroundColor Green
Write-Host " Serveur en ligne kassMedical+ installé" -ForegroundColor Green
Write-Host "=============================================================" -ForegroundColor Green
Write-Host " Adresse pour les cliniques : https://${ip}:$Port"
Write-Host " Empreinte du certificat    : $empreinte"
Write-Host ""
Write-Host " Copiez ces lignes et envoyez-les à Claude (rien de secret)."
Write-Host " Si vous avez un pare-feu chez Contabo, ouvrez-y aussi le port $Port (TCP)."
Read-Host "Appuyez sur Entrée pour fermer"
