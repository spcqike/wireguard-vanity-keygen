# WireGuard Vanity Hybrid · 8bc503b-hybrid.1

Experimentelle, unsignierte x64-Ausgabe für Windows und Linux auf Basis von [wireguard-vanity-keygen](https://github.com/axllent/wireguard-vanity-keygen/tree/8bc503b5b6dc0cdc912bf457b4d662e1d153cdcc). Die GPU benötigt einen lokal installierten Vulkan-Grafiktreiber. Der reine CPU-Modus funktioniert auch ohne Vulkan. Die Anwendung läuft offline. Der Grafiktreiber verarbeitet bei GPU- und Hybridsuche private Schlüssel. Für produktive Schlüssel empfehlen wir bis zur unabhängigen Prüfung den CPU-Modus.

## PowerShell

Das ZIP entpacken und im Ordner der EXE ein Terminal öffnen. Der erste Befehl listet die Vulkan-Geräte. Der zweite vergleicht vier native CPU-Threads mit GPU allein und vier Threads plus GPU.

```powershell
.\wg-vanity-hybrid.exe --list-gpus
.\wg-vanity-hybrid.exe --benchmark -t 4 --batch 4096 --report benchmark-4.json
```

Die Auswahl bevorzugt eine integrierte GPU. Bei mehreren Geräten im Starttext den Namen kontrollieren. Mit `--gpu-index 1` lässt sich gezielt Gerät 1 aus der Liste wählen. Ein erkannter Softwareadapter lässt sich nur ausdrücklich über seinen Index aktivieren. Wenn der Treiber fehlt, das Gerät ausfällt oder die Prüfung scheitert, meldet das Programm einen Fehler. Die GPU-Modi wechseln dann nicht still auf die CPU.

Für einen zweiten Vergleich auf einem Prozessor mit 16 logischen CPUs eignet sich ein Lauf mit 15 Threads.

```powershell
.\wg-vanity-hybrid.exe --benchmark -t 15 --report benchmark-15.json
```

Für die Suche mit einem der beiden Präfixe `ike/` oder `ik3/` dient der folgende Befehl. Die angegebene Datei enthält private Schlüssel. Nur in einem geschützten Ordner ausführen und die Schlüsseldatei vertraulich behandeln. Unter Windows gelten die Berechtigungen des Ordners.

```powershell
.\wg-vanity-hybrid.exe --device hybrid -t 4 --no-estimate -j keys.json '^(ike/|ik3/)'
```

Getrennte Argumente wie `ike/ ik3/` suchen je einen Treffer. `-l 2` fordert je zwei Treffer an. `-c` beachtet Groß- und Kleinschreibung. `-T 60s` begrenzt die Suche nach der Initialisierung. Ein laufendes GPU-Paket kann den Abbruch verzögern. Ohne `-j` erscheinen auch private Schlüssel im Terminal. Mit Strg+C lässt sich das Programm beenden.

## Linux

Das tar.gz entpacken und in das Verzeichnis mit dem Programm wechseln.

```sh
./wg-vanity-hybrid --list-gpus
./wg-vanity-hybrid --benchmark -t 4 --report benchmark-4.json
./wg-vanity-hybrid --device hybrid -t 4 --no-estimate -j keys.json '^(ike/|ik3/)'
```

## Betriebsarten und Messverfahren

- Ohne `--device` läuft die Suche auf der CPU. Mit `--device gpu` berechnet die GPU die öffentlichen Schlüssel und die CPU prüft Präfixe und Treffer. Mit `--device hybrid` laufen zusätzlich die mit `-t` angegebenen CPU-Worker. Beide Pfade teilen die Trefferlimits.
- `--batch` akzeptiert Vielfache von 64 bis 4.096, voreingestellt sind 4.096. Jedes Schlüsselpaar beginnt mit unabhängigen Zufallsdaten aus Go crypto/rand. Die GPU führt den gleichen WGSL-Code für X25519 aus wie das Portal. [GoGPU](https://github.com/gogpu/wgpu) übersetzt ihn für Vulkan.
- Der Starttest vergleicht ein vollständiges Paket mit Go crypto/ecdh. Während der Suche prüft die CPU den ersten öffentlichen Schlüssel jedes Pakets und jeden GPU-Treffer mit curve25519-voi. Der Eingabepuffer wird nach dem Durchlauf geleert. Kopien in Betriebssystem, Treiber und Hardware lassen sich nicht ausschließen.
- Der normale Startbenchmark dauert etwa zwei Sekunden. `--no-estimate` überspringt diese Geschwindigkeitsmessung. Der GPU-Selbsttest bleibt aktiv.
- `--benchmark` vergleicht standardmäßig CPU, GPU und Hybrid. `--device cpu` oder `--device gpu` beschränkt die Messung. Nach je 500 ms Aufwärmen pro Modus folgen drei Runden mit `vpn`, `test`, `wolke` in rotierender Modusreihenfolge. Pro Lauf sind drei Sekunden vorgesehen. `--sample 5s` verlängert die einzelnen Messungen. Der letzte GPU-Block zählt vollständig einschließlich der benötigten Zeit. Die Summe beider Zähler geteilt durch die reale Laufzeit ergibt den Gesamtdurchsatz. Der Faktor vergleicht Hybrid und CPU bei identischer CPU-Threadzahl über ihre Mediane.
- `--report` speichert ausschließlich Messdaten, Gerätedaten und die festen Testwörter. Die Testschlüssel werden verworfen. `-j` ist für private Suchergebnisse reserviert. Beide Dateitypen erfordern jeweils einen neuen Dateinamen.

## Selbst bauen

Download-Archive enthalten den Quellcode im Ordner src; im Git-Repository liegen die Quelldateien direkt im Projektverzeichnis. Für die veröffentlichten Dateien wurde Go 1.27.5 unter Linux verwendet. Die folgenden Befehle im jeweiligen Quellordner mit Bash oder sh ausführen.

```sh
go mod download
go mod verify
CGO_ENABLED=0 go test -tags=wgpu_nodx12,wgpu_nogles,wgpu_nosoftware ./...
sh build.sh
```

Die beiden Programme liegen danach in dist. Alternativ die EXE direkt in PowerShell bauen.

```powershell
$env:CGO_ENABLED = "0"
go build -mod=readonly -trimpath -buildvcs=false -tags=wgpu_nodx12,wgpu_nogles,wgpu_nosoftware -ldflags="-s -w -X main.appVersion=8bc503b-hybrid.1" -o wg-vanity-hybrid.exe .
```

Der Shader liegt in gpu/public.wgsl. Nur bei Änderungen an seiner Quelle gpu/x25519.js ist zum Regenerieren `go generate ./gpu` mit Node.js nötig. Für den optionalen Vulkan-Integrationstest `WG_TEST_GPU` auf die gewünschte Gerätenummer setzen. Die Tests vergleichen je zwei Pakete zu 64 und 4.096 öffentlichen Schlüsseln gegen Go crypto/ecdh. Getestet wurde mit SwiftShader unter Linux und Wine. Eine Messung auf einer physischen Radeon steht aus.
