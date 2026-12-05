# WingCut

WingCut ist ein Desktop-Programm zum Entwerfen von Tragflächen und zum
Schneiden der Schaumkerne auf einem 4-Achsen-CNC-Heißdrahtschneider.

> **Status:** in Entwicklung. Entwurf und Vorschau funktionieren, die
> Ansteuerung der Maschine entsteht gerade.

## Funktionen

- **Profile:** Import von `.dat`-Dateien (Selig- und Lednicer-Format),
  NACA-Generator, eigene Profilbibliothek
- **Tragflächen:** mehrere Sektionen mit Pfeilung, Schränkung (mit
  wählbarem Drehpunkt) und V-Form
- **Kerne:** Beplankung, Holm- und Steckungskanäle, Aufteilung in
  schneidbare Kernstücke
- **Vorschau** der Rippen und Kerne
- **Maschine:** serielle Verbindung zu GRBL, Erkennung der passenden
  Firmware
- Oberfläche auf Englisch und Deutsch

## Hardware

WingCut ist für einen Heißdrahtschneider mit zwei Türmen ausgelegt:

| Achse | Turm   | Richtung   |
|-------|--------|------------|
| X     | links  | horizontal |
| Y     | links  | vertikal   |
| U     | rechts | horizontal |
| V     | rechts | vertikal   |

Als Steuerung dient ein Arduino Mega 2560 mit RAMPS-Board und
[GRBL-Mega-5X](https://github.com/fra589/grbl-Mega-5X). WingCut bringt eine
passend konfigurierte Firmware mit (siehe [Firmware](#firmware)).

## Bauen

Voraussetzung ist Go 1.26 oder neuer.

```sh
go build -o wingcut .
./wingcut
```

Unter Linux braucht [Gio](https://gioui.org/doc/install/linux) zusätzlich
die Entwicklungspakete für Wayland/X11 und OpenGL ES. Für den Zugriff auf
die serielle Schnittstelle muss der Benutzer meist in der Gruppe `dialout`
sein.

Tests:

```sh
go test ./...
```

Standardmäßig schreibt WingCut sein Log nach `wingcut.log` im
Konfigurationsverzeichnis. Mit `WINGCUT_MODE=development` landet es auf der
Konsole.

## Firmware

`internal/firmware/grbl-mega-5x.hex` ist ein Build von GRBL-Mega-5X mit
folgenden Änderungen (`firmware/config.patch`):

- 4 lineare Achsen mit den Namen X, Y, U, V
- Referenzfahrt zuerst vertikal (Y, V), dann horizontal (X, U); die
  Endschalter liegen bei 0
- keine Sperre nach dem Einschalten ohne Referenzfahrt

Zum Neubauen werden `git` und [PlatformIO](https://platformio.org/)
benötigt:

```sh
firmware/build.sh
```

Das Skript lädt den festgelegten Commit
(`baaa1be3fe6c33a287695bbd57121da0b2979d9c`), wendet den Patch an und
kopiert das Ergebnis nach `internal/firmware/`.

## Lizenz

WingCut steht unter der [GNU General Public License v3.0](LICENSE).

Die mitgelieferte Firmware basiert auf
[GRBL-Mega-5X](https://github.com/fra589/grbl-Mega-5X) und
[Grbl](https://github.com/gnea/grbl), beide ebenfalls GPLv3. Der Quellcode
ist über den oben genannten Commit und `firmware/config.patch` vollständig
reproduzierbar.
