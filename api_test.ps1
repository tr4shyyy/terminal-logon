$key = Get-Content .\.env | ForEach-Object {
    if ($_ -match '^OPENWEATHER_API_KEY=(.*)$') {
        $matches[1].Trim('"'' ')
    }
} | Select-Object -First 1

$endpoint = 'https://api.openweathermap.org/data/2.5/forecast?lat=42.9956&lon=-71.4548&units=metric'
try {
    $result = Invoke-WebRequest -Uri "$endpoint&appid=$([uri]::EscapeDataString($key))" -ErrorAction Stop
} catch {
    throw 'OpenWeather request failed.'
}
$result.StatusCode
