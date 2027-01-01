# wg-vanity · 8bc503b-fast.3

Portable, inoffizielle Fassung von [axllent/wireguard-vanity-keygen](https://github.com/axllent/wireguard-vanity-keygen/tree/8bc503b5b6dc0cdc912bf457b4d662e1d153cdcc). Der Ordner enthält den vollständigen Quellcode für die hier gebauten Programme. Die ursprüngliche Dokumentation steht in UPSTREAM.md, die Lizenz in LICENSE.

Die CPU-Suche in fast.3 arbeitet inkrementell nach dem [Vorschlag von axllent](https://github.com/axllent/wireguard-vanity-keygen/issues/1#issuecomment-8248455521). Jeder Worker beginnt jeden Block mit einem neuen Zufallswert aus crypto/rand. Die bis zu 4.096 Kandidaten innerhalb eines Blocks sind verwandt. Deshalb verlässt höchstens ein Treffer den Block, auch bei überlappenden Suchmustern. Alle übrigen Kandidaten werden verworfen. Go crypto/ecdh prüft jedes ausgegebene Paar. Diese Implementierung wurde nicht unabhängig auditiert.

Mit `--benchmark -t 4` misst du vpn, test und wolke für je zwei Sekunden ohne Schlüsselausgabe. Optional folgen eigene Suchmuster. Die normale Suche misst die Geschwindigkeit vor dem Start mit denselben Mustern und getrennten Zählern. Mit `--no-estimate` beginnt sie direkt.

Diese Ausgabe hat keinen Updater. `-v` gibt die lokale Version aus. Mit `-j` landen die Schlüsselpaare nur in einer neuen Datei und werden nicht zusätzlich im Terminal ausgegeben. Unter Linux und macOS fordert das Programm beim Anlegen 0600 an. Unter Windows gelten die Berechtigungen des Zielordners. Verwende für private Schlüssel einen geschützten Ordner.

## Macs mit Apple Silicon

Für Macs mit M-Chip und für das MacBook Neo mit A18 Pro dieselbe macOS-Version wählen. Die Datei ist ein ARM64-Terminalprogramm für macOS ab Version 12. Sie läuft nicht unter iOS oder iPadOS. Die Linux-ARM64-Datei ist für Linux bestimmt.

Nach dem Entpacken im Terminal im Ordner der Datei `wg-vanity` starten.

```sh
./wg-vanity --version
./wg-vanity --no-estimate -j wg-keys.json '^(ike/|ik3/)'
```

Der zweite Befehl erzeugt ein Schlüsselpaar für eines der beiden Präfixe und legt es in einer neuen Datei mit privatem Schlüssel ab. Nur den öffentlichen Schlüssel weitergeben.

## Selbst bauen

Für die mitgelieferten Programme wurde Go 1.25.14 verwendet. Die Modulversionen sind in go.mod und go.sum festgelegt. Beim ersten Build lädt Go die Abhängigkeiten, wenn sie noch nicht lokal vorliegen. Bash und Go genügen für alle fünf Zielplattformen.

```bash
go mod download
go mod verify
CGO_ENABLED=0 go test ./...
bash build.sh
```

Die Programme liegen anschließend in dist. Die Datei SHA256-BINARIES.txt nennt die Prüfsummen der ausführbaren Dateien im jeweiligen Unterordner. Der macOS-Build trägt die Ad-hoc-Signatur des Go-Linkers. Er hat keine Apple Developer ID und ist nicht von Apple notarisiert. Die fünf Binärdateien lassen sich mit der genannten Go-Version unter Linux und den Standardoptionen für die CPU nachbauen.

Alternativ nur das lokale System bauen, z. B. unter Windows mit PowerShell im entpackten Quellordner.

```powershell
$env:CGO_ENABLED = "0"
go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.appVersion=8bc503b-fast.3" -o wg-vanity.exe .
```


## CPU-Blöcke in fast.3

Der Vorfilter prüft zunächst das erste mögliche Base64-Zeichen. Die reguläre Suche prüft alle verbleibenden Kandidaten. Komplexe reguläre Ausdrücke verwenden den vollständigen Vergleich.

Mit `--benchmark-blocks -t 4` vergleichst du 64, 128, 256, 512, 1.024, 2.048 und 4.096 Kandidaten pro Block. Ohne Argument gilt das Präfix `test`. Eigene Suchmuster werden gemeinsam wie bei der Suche geprüft. Der Test verwirft alle Treffer. Die Reihenfolge wechselt in jeder der drei Runden. Nach je 250 ms Aufwärmen folgt eine Sekunde Messzeit einschließlich des letzten Blocks. Verglichen wird der Median mit 1.024 als Referenz. Laufzeit etwa 27 Sekunden. Für vergleichbare Ergebnisse lasse die Threadzahl und die Stromversorgung unverändert.

```powershell
.\wg-vanity.exe --benchmark-blocks -t 4 '^(ike/|ik3/)'
.\wg-vanity.exe --block 1024 -t 4 -j keys.json '^(ike/|ik3/)'
```

Ersetze 1024 durch die Empfehlung. Die zweite Zeile speichert einen echten Treffer in einer neuen Datei mit privatem Schlüssel. Ohne explizite Blockgröße gilt für einzelne Präfixe mit einem Zeichen 32, mit zwei Zeichen 256 und sonst 1.024.
