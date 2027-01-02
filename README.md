# wg-vanity · 846a5c9-fast.13

Portable, inoffizielle Fassung von [axllent/wireguard-vanity-keygen](https://github.com/axllent/wireguard-vanity-keygen/tree/8bc503b5b6dc0cdc912bf457b4d662e1d153cdcc). Der Ordner enthält den vollständigen Quellcode für die hier gebauten Programme. Die ursprüngliche Dokumentation steht in UPSTREAM.md, die Lizenz in LICENSE.

Die CPU-Suche in fast.13 übernimmt die Blockberechnung und Regex-Filter aus [axllent v1.1.0, Commit 846a5c9](https://github.com/axllent/wireguard-vanity-keygen/releases/tag/v1.1.0). Für die Berechnung innerhalb eines Blocks verwendet fast.13 das Paket `math/fp25519` aus Cloudflare CIRCL v1.6.5. Beim Start fasst der Generator die Umwandlung der öffentlichen Tabelleneinträge in Gruppen von bis zu 64 zusammen. Die Anpassung unterstützt weiterhin wählbare Blockgrößen, mit 1.024 als Standard ab drei Präfixzeichen. Das Original verwendet 1.025. Jeder Worker startet mit crypto/rand und setzt die Folge über Blockgrenzen fort. Die Kandidaten derselben Folge sind mathematisch verwandt. Vor der Ausgabe eines Treffers prüft Go crypto/ecdh das Schlüsselpaar und der Worker wählt einen neuen zufälligen Start. Pro Folge wird höchstens ein Paar ausgegeben. Ein Zwischenstand speichert keinen internen Rechenzustand. Beim Fortsetzen starten die Worker wieder mit frischem Zufall. Diese Implementierung wurde nicht unabhängig auditiert.

Mit `--benchmark -t 4` misst du vpn, test und wolke für je zwei Sekunden ohne Schlüsselausgabe. Optional folgen eigene Suchmuster. Die normale Suche misst die Geschwindigkeit vor dem Start mit denselben Mustern und getrennten Zählern. Mit `--no-estimate` beginnt sie direkt.

Diese Ausgabe hat keinen Updater. `-v` gibt die lokale Version aus. Mit `-j` landen die Schlüsselpaare nur in einer neuen Datei und werden nicht zusätzlich im Terminal ausgegeben. Unter Linux und macOS fordert das Programm beim Anlegen 0600 an. Unter Windows gelten die Berechtigungen des Zielordners. Verwende für private Schlüssel einen geschützten Ordner.

## Native Berechnung in fast.13

Windows und Linux auf x64 verwenden ab Blockgröße 512 vier parallele Rechenbahnen, wenn AVX2 zur Verfügung steht. Unterstützt die CPU zusätzlich AVX512F, AVX512DQ und AVX512IFMA und kann das Betriebssystem diese Befehle nutzen, probiert fast.13 den experimentellen Achtfach-Code. Vor der ersten Verwendung prüft das Programm 528 öffentliche Werte aus zwei Blöcken mit Go X25519. Anschließend prüft es die Gruppen an beiden Rändern eines Blocks nochmals mit aktivem Vorfilter. Bei einer Abweichung meldet es den Fehler und bleibt für den ganzen Prozess bei AVX2. Die Überprüfung jedes echten Treffers bleibt unabhängig davon aktiv.

Für kleinere Blöcke und auf x64 ohne AVX2 bleibt der bisherige skalare Rechenweg aktiv. ARM64 verwendet weiterhin die portable Berechnung. Bei Blöcken ab 512 kann ein Vorfilter die ersten beiden Base64-Zeichen mit einem einzigen Tabellenzugriff prüfen. Jeder mögliche Treffer durchläuft weiter den vollständigen Abgleich.

Bei passenden Präfixen und verankerten regulären Ausdrücken prüft fast.13 auf x64 die ersten zwei Bytes in Vierer- oder Achtergruppen. Dazu reichen Teile der letzten Berechnung. Die Prüfung lässt beide möglichen Werte bei einem Übertrag zu. Wenn eine Gruppe einen Treffer enthalten könnte, berechnet der Generator die vollständigen öffentlichen Schlüssel dieser Gruppe. Er prüft die Kandidaten in ihrer ursprünglichen Reihenfolge. Andernfalls überspringt er die restliche Berechnung der Gruppe. Bei zu vielen erlaubten Bytekombinationen oder einem späteren Suchfenster läuft die bisherige vollständige Berechnung. Die Anzeige `Early group filter on fast.13: true` bestätigt den aktiven Filter beim Vergleich. GPU-Testversion und Browser bleiben unverändert.

### Auf dem eigenen Prozessor vergleichen

```powershell
.\wg-vanity.exe --benchmark-simd -t 15 --block 4096 '^(ike/|ik3/)'
```

Die Messung dauert rund 23 Sekunden. Wenn dein Gerät weniger als 15 logische Prozessoren meldet, passe die Threadzahl an oder lasse `-t 15` weg. Die erste Zeile mit Blockgröße nennt die aktiven Rechenwege. `[AVX512-IFMA x8]` kennzeichnet die acht parallelen Bahnen. Bei zweimal `[AVX2 x4]` siehst du vor allem die Wirkung des neuen Filters. Die VM für die [veröffentlichten Messungen](benchmarks/native/release-13.csv) verfügt nur über AVX2. Die Achtfach-Berechnung wurde im Emulator auf korrekte Ergebnisse geprüft. Der Geschwindigkeitsgewinn auf entsprechender Hardware ist offen.

Der Test vergleicht den Rechenweg von fast.11 und die automatische Wahl von fast.13 innerhalb derselben EXE. Beide erhalten dasselbe Suchmuster, dieselbe Blockgröße und dieselbe Threadzahl. Fünf Runden wechseln die Reihenfolge. Jeder Lauf hat 250 ms Vorlauf und zwei Sekunden Messzeit. Alle Treffer werden verworfen. Die letzte Zeile nennt Mediane und prozentuale Änderung. Für 24 unabhängige Suchziele verwende zum Beispiel

```powershell
.\wg-vanity.exe --benchmark-simd -t 15 --block 4096 --expand '^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/'
```

Mit `--fast11` kannst du auch bei einer echten Suche den Rechenweg von fast.11 samt bisherigem Filter wählen. `--scalar` deaktiviert beide SIMD-Varianten. Diese Optionen schließen einander aus und können nicht mit `--benchmark-simd` kombiniert werden.

Die Vektorschleifen in `keygen/vector_amd64.s` und `keygen/ifma_amd64.s` sind bereits erzeugt. Nach Änderungen an `keygen/genavx2.go` oder `keygen/genifma.go` kannst du sie auf x64 mit `go generate ./keygen` neu erzeugen.

Der Header `keygen/fp_amd64.h` stammt unverändert aus `math/fp25519` von Cloudflare CIRCL v1.6.5. Die angepassten Routinen in `keygen/registers_amd64.h` und die Subtraktion und kanonische Ausgabe in `keygen/pairs_amd64.s` basieren auf demselben Modul. Die Lizenz steht in THIRD-PARTY.txt. Wenn du CIRCL aktualisierst, gleiche alle drei Dateien mit dem neuen Modul ab. Die Tests vergleichen die Schleifen mit der portablen Implementierung und die öffentlichen Schlüssel mit Go X25519. Für die portable Variante gibt es auch den Build-Tag `purego`.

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
go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.appVersion=846a5c9-fast.13" -o wg-vanity.exe .
```


## Alle Varianten eines Präfixes mit fast.5 suchen

Die native CPU-Version kann mit `--expand` aus einem verankerten regulären Ausdruck einzelne Präfixe bilden. Die Vorschau erzeugt keine Schlüssel und schreibt keine Datei.

```powershell
$regex = '^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/'
.\wg-vanity.exe --expand --list-targets $regex
.\wg-vanity.exe --expand -t 4 --block 4096 -j varianten.json $regex
.\wg-vanity.exe --resume varianten.json
```

Der zweite Programmaufruf sucht alle 24 Präfixe gleichzeitig. Die letzte Zeile ist für den Neustart nach einer Pause vorgesehen. Unter Linux und macOS verwende `./wg-vanity` und setze das Muster direkt in einfache Anführungszeichen. Die JSON-Datei enthält private Schlüssel. Verwende einen geschützten Ordner und einen neuen Dateinamen.

- Standardmäßig genügt ein Treffer je Ziel. Mit `-l 2` sind es zwei je Ziel, hier 48 Schlüsselpaare. Ein Treffer wird nur einem Ziel gutgeschrieben. Bei Überschneidungen hat das längste offene Präfix Vorrang.
- Ohne `-c` gelten große und kleine Buchstaben als gleich. Doppelte Ziele werden zusammengefasst. Mit `-c` muss die Schreibweise genau stimmen.
- Der Zähler zeigt vollständig erfüllte Ziele. Die JSON-Datei speichert unter `patterns` die einzelnen Präfixe. Mit `--resume` werden nur die offenen Ziele fortgesetzt. Ältere Suchstände behalten ihre ursprüngliche Zielaufteilung.
- Ohne `--expand` gilt ein Regex wie bisher als ein Suchziel. Mit `--expand --benchmark` werden alle Varianten gemeinsam gemessen.
- Für die Expansion müssen Regexe mit `^` beginnen. Unterstützt sind gruppierte Alternativen, Base64-Zeichen, positive Zeichenklassen, optionale Teile und begrenzte Wiederholungen. Ein wörtliches Plus im Regex wird mit `\+` geschrieben. Leere Präfixe, Platzhalter und unbegrenzte Wiederholungen werden abgelehnt. Die Expansion ist auf 4.096 verschiedene Präfixe mit je maximal 42 Zeichen begrenzt. Sehr komplexe Ausdrücke können schon vorher abgewiesen werden.

## Native CPU-Suche mit Zwischenständen ab fast.4

In PowerShell starten und später mit der zweiten Zeile fortsetzen. Unter Linux und macOS ersetze `.\wg-vanity.exe` durch `./wg-vanity`.

```powershell
.\wg-vanity.exe --no-estimate -t 4 --block 1024 -l 2 -j suche.json vpn '^(ike/|ik3/)'
.\wg-vanity.exe --resume suche.json
```

Der erste Aufruf verlangt zwei Treffer je Suchmuster. Ohne `--expand` zählt eine geklammerte Alternative als ein Muster. Mit `-j` legt das Programm die JSON-Datei vor der Suche neu an. Bestehende Dateien bleiben geschützt. Die Datei enthält private Schlüssel. Verwende einen geschützten lokalen Ordner. Lass die Datei und die leere Sperrdatei mit der Endung `.lock` während der Suche unverändert. Die Sperrdatei darf nach dem Ende liegen bleiben. Eine neue Suche benötigt einen neuen Dateinamen.

Während der Suche zeigt das Terminal jede Sekunde die aktive Laufzeit, den aktuellen Durchsatz, die Zahl der geprüften Kandidaten und den Stand je Muster. Mit `-j` bleiben Schlüssel aus der Konsole. Die Datei enthält unter `results` die Paare und ihren nullbasierten `patternIndex` in `patterns`. Die gleich geordneten `counts` zeigen die Treffer je Muster. Nach jedem Treffer, mindestens einmal pro Minute sowie beim regulären Beenden wird die Datei über eine temporäre Datei im selben Ordner aktualisiert. Ein Speicherfehler stoppt die Suche. Bei einem harten Abbruch zählt der letzte erfolgreiche Speicherstand. Eine zurückgebliebene temporäre Datei kann ebenfalls private Schlüssel enthalten.

Drücke einmal Strg+C und warte auf die Abschlussmeldung. Auch ein Zeitlimit wie `-T 30m` speichert den Zwischenstand. `--resume` liest die Muster, Schreibweise und Limits, prüft die gespeicherten Paare und setzt nur offene Treffer mit frischem Zufall fort. Es wird kein Generatorzustand gespeichert. Versuche und aktive Laufzeit werden aus dem letzten Speicherstand weitergezählt. Nach einem Absturz kann die Datei noch den Status `running` haben und lässt sich trotzdem fortsetzen. Die Optionen `-t` und `--block` können beim Fortsetzen geändert werden. Ein Zeitlimit gilt pro Aufruf. Ohne JSON-Datei ist kein Neustart mit Zwischenstand möglich. JSON aus fast.3, Browser und Hybrid enthält die nötigen Suchdaten nicht.

## CPU-Blöcke ab fast.3

Der Vorfilter prüft bis zu zehn Base64-Zeichen vor der Kodierung. In fast.8 kann er feste Wiederholungen und Platzhalter am Anfang berücksichtigen. Zum Beispiel verlangt `^.{4}claw` die Zeichenfolge `claw` ab Position fünf. `.*test.*` sucht die Zeichenfolge im gesamten öffentlichen Schlüssel. Der Generator prüft mögliche Treffer immer noch mit dem vollständigen Ausdruck.

```powershell
.\wg-vanity.exe --benchmark -t 4 '^(ike/|ik3/)' '^.{4}claw' '.*test.*'
```

Mit `--benchmark-blocks -t 4` vergleichst du 64, 128, 256, 512, 1.024, 2.048 und 4.096 Kandidaten pro Block. Ohne Argument gilt das Präfix `test`. Eigene Suchmuster werden gemeinsam wie bei der Suche geprüft. Der Test verwirft alle Treffer. Die Reihenfolge wechselt in jeder der drei Runden. Nach je 250 ms Aufwärmen folgt eine Sekunde Messzeit einschließlich des letzten Blocks. Verglichen wird der Median mit 1.024 als Referenz. Laufzeit etwa 27 Sekunden. Für vergleichbare Ergebnisse lasse die Threadzahl und die Stromversorgung unverändert.

```powershell
.\wg-vanity.exe --benchmark-blocks -t 4 '^(ike/|ik3/)'
.\wg-vanity.exe --block 1024 -t 4 -j keys.json '^(ike/|ik3/)'
```

Ersetze 1024 durch die Empfehlung. Die zweite Zeile speichert einen echten Treffer in einer neuen Datei mit privatem Schlüssel. Ohne explizite Blockgröße gilt für einzelne Präfixe mit einem Zeichen 32, mit zwei Zeichen 256 und sonst 1.024.
