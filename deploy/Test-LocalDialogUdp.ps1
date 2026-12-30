[CmdletBinding()]
param([ValidateRange(1024,65535)][int]$Port = 17882)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$sent = [Text.Encoding]::ASCII.GetBytes('DIALOG07-PROBE-' + [Guid]::NewGuid().ToString('N'))
$target = [System.Net.IPEndPoint]::new([System.Net.IPAddress]::Loopback, $Port)
$udp = [System.Net.Sockets.UdpClient]::new([System.Net.Sockets.AddressFamily]::InterNetwork)
try {
    $udp.Client.ReceiveTimeout = 4000
    $udp.Connect($target)
    [void]$udp.Send($sent, $sent.Length)
    $from = [System.Net.IPEndPoint]::new([System.Net.IPAddress]::Loopback, 0)
    $result = $udp.Receive([ref]$from)
    if ($from.Address.ToString() -ne '127.0.0.1' -or $from.Port -ne $Port -or [Convert]::ToBase64String($sent) -cne [Convert]::ToBase64String($result)) {
        throw 'UDP_ROUNDTRIP_UNVERIFIED'
    }
    'UDP_ROUNDTRIP_PASS (bind; no media evidence)'
} catch {
    'UDP_ROUNDTRIP_NOT_CONFIRMED (no open ports or firewall changes recommended)'
    exit 1
} finally {
    $udp.Dispose()
}
