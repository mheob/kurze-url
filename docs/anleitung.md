# kurze.url: Anleitung für Vereine

Mit kurze.url legt ihr kurze, gut lesbare Links an, macht daraus QR-Codes und seht, wie oft sie genutzt werden. Diese Anleitung erklärt alles Wichtige für die Arbeit in der Web-App. Technisches Wissen braucht ihr dafür nicht.

## Anmelden

Ein Konto bekommt ihr nur per Einladung. Selbst registrieren könnt ihr euch nicht.

1. Öffnet <https://kurze-url.app> und wählt **Anmelden**.
2. Gebt die E-Mail-Adresse ein, unter der ihr eingeladen wurdet, und wählt **Link zusenden**.
3. Öffnet die E-Mail und klickt auf den Link darin. Ein Passwort gibt es nicht.

Kommt keine E-Mail an, seht im Spam-Ordner nach und prüft die Adresse. Die App meldet aus Sicherheitsgründen auch dann, dass ein Link unterwegs ist, wenn es zu der Adresse kein Konto gibt.

Gehört ihr zu mehreren Vereinen, wechselt ihr oben in der Seitenleiste zwischen ihnen. Unten in der Seitenleiste stellt ihr Sprache und Farbschema um und meldet euch ab.

## Was ihr dürft

Jede Person hat in ihrem Verein eine Rolle:

| Rolle       | Darf                                                                   |
| ----------- | ---------------------------------------------------------------------- |
| Leserecht   | Links, Statistiken und QR-Codes ansehen                                |
| Bearbeitung | zusätzlich Links, Passwörter, Ordner und Tags anlegen und ändern       |
| Admin       | zusätzlich Mitglieder verwalten, Domains einrichten, den Verlauf lesen |
| Eigentum    | alles, auch das Eigentumsrecht an andere vergeben                      |

Fehlt euch ein Knopf, der hier beschrieben ist, reicht eure Rolle dafür nicht aus. Fragt dann jemanden mit Admin- oder Eigentumsrecht.

### Mitglieder hinzufügen

Ab der Rolle Admin:

1. Öffnet **Mitglieder**.
2. Gebt unter **Jemanden hinzufügen** die E-Mail-Adresse ein und wählt eine Rolle.
3. Wählt **Zum Verein hinzufügen**.

Wer noch kein Konto hat, bekommt eine Einladung per E-Mail. Wer schon eins hat, ist sofort dabei, wird aber **nicht benachrichtigt**. Sagt der Person dann selbst Bescheid.

Ein Verein braucht immer mindestens eine Person mit Eigentumsrecht.

## Einen Link anlegen

1. Öffnet **Kurzlinks** und wählt **Link erstellen**.
2. Tragt bei **Ziel-URL** die vollständige Adresse ein, zum Beispiel `https://example.org/sommerfest`. Sie muss mit `https://` beginnen.
3. Wenn ihr mögt, tragt bei **Kurzpfad** ein Wunschwort ein, zum Beispiel `sommerfest`. Erlaubt sind 3 bis 64 Zeichen: Buchstaben ohne Umlaute, Ziffern, `-` und `_`, am Anfang und Ende ein Buchstabe oder eine Ziffer. Groß- und Kleinschreibung spielt keine Rolle. Lasst ihr das Feld leer, erzeugt die App einen Pfad.
4. Wählt bei Bedarf die weiteren Angaben (siehe unten).
5. Wählt **Speichern**.

In der Liste kopiert ihr den fertigen Kurzlink mit **Kopieren**.

Die weiteren Angaben:

- **Weiterleitungstyp:** Lasst **302** stehen. Bei 301 merken sich Browser die Weiterleitung dauerhaft. Klicks werden dann nicht mehr gezählt, und wenn ihr das Ziel später ändert, bekommen frühere Besucher das nicht mit.
- **Läuft ab am:** Ab diesem Zeitpunkt leitet der Link nicht mehr weiter. Besucher sehen den Hinweis „Link abgelaufen“.
- **Klicks für diesen Link zählen:** Ist das Häkchen aus, entsteht keine Statistik.
- **Zieldomain:** Erscheint nur, wenn euer Verein eine eigene Domain eingerichtet hat. Die Domain lässt sich später nicht ändern.
- **Ordner** und **Tags:** siehe unten.

Kurzpfade auf der gemeinsamen Domain teilen sich alle Vereine. Ist euer Wunschwort vergeben, nehmt ein anderes, etwa mit eurem Vereinskürzel.

### Ändern und löschen

Wählt in der Liste **Bearbeiten**. Das Ziel könnt ihr jederzeit ändern, der Kurzlink bleibt gleich.

> **Vorsicht beim Kurzpfad:** Ändert ihr ihn, funktioniert die alte Adresse nicht mehr. Gedruckte QR-Codes und bereits geteilte Links laufen dann ins Leere.

Mit **Löschen** entfernt ihr den Link endgültig. Wer die alte Adresse öffnet, sieht „Link nicht gefunden“.

## QR-Code

Jeder Link hat einen QR-Code. Ihr findet ihn auf der Seite des Links (**Bearbeiten** oder **Einzelheiten**).

1. Wählt das **Dateiformat**: SVG für den Druck (beliebig vergrößerbar), PNG für Bildschirme.
2. Stellt bei Bedarf **Farbe des Codes** und **Hintergrundfarbe** ein. Nehmt einen dunklen Code auf hellem Grund, sonst kann die Kamera ihn nicht lesen. Die App lehnt zu schwache Kontraste ab.
3. Beim PNG könnt ihr die **Größe in Pixeln** wählen (64 bis 2048).
4. Wählt **Herunterladen**.

Der Code enthält den Kurzlink, nicht das Ziel. Ihr könnt das Ziel also ändern, ohne Plakate neu zu drucken. Scans zählt die Statistik getrennt von normalen Klicks.

Scannt den Code vor dem Drucken einmal mit eurem Handy.

## Passwortschutz

Ein geschützter Link leitet erst weiter, wenn das richtige Passwort eingegeben wurde.

1. Öffnet die Seite des Links.
2. Gebt unter **Passwortschutz** ein Passwort ein und wählt **Link schützen**.
3. Gebt das Passwort an die Personen weiter, die den Link öffnen sollen.

Das Passwort braucht 8 bis 128 Zeichen, davon mindestens 4 verschiedene. Häufige Passwörter und solche, die sich aus dem Link, dem Ziel oder dem Vereinsnamen erraten lassen, lehnt die App ab. Niemand kann ein gesetztes Passwort wieder anzeigen. Habt ihr es vergessen, wählt **Passwort ändern**. Mit **Schutz entfernen** ist der Link wieder offen.

Der Schutz gilt für die Weiterleitung. Wer die Zieladresse kennt, kann sie weiterhin direkt öffnen.

## Ordner und Tags

Mit beiden haltet ihr Ordnung in vielen Links:

- Ein Link liegt in **höchstens einem Ordner**, zum Beispiel „Veranstaltungen“.
- Ein Link kann **bis zu 10 Tags** tragen, zum Beispiel „2027“ und „Jugend“.

Ordner legt ihr unter **Ordner** mit **Ordner anlegen** an, Tags unter **Tags** mit **Tag anlegen** oder direkt beim Bearbeiten eines Links. Dort weist ihr sie auch zu. Über der Linkliste filtert ihr nach Ordner und Tag.

Löscht ihr einen Ordner oder Tag, bleiben die Links erhalten. Ein Verein kann bis zu 100 Ordner und 200 Tags anlegen.

## Statistik

Öffnet die Seite eines Links und wählt **Statistik**. Ihr seht:

- Klicks und Besucher im gewählten Zeitraum (7, 30 oder 90 Tage oder ein eigener Zeitraum), auch als Verlauf und Tabelle
- Aufschlüsselungen, etwa nach Gerät, Betriebssystem, Browser, Land, Verweis und Kampagnenquelle
- wie viele Aufrufe über den QR-Code kamen
- wie viel davon von Bots stammt (**Bot-Anteil zeigen**)

Gut zu wissen:

- **Besucher werden pro Tag gezählt.** Wer an drei Tagen wiederkommt, zählt dreimal.
- Statistiken werden **90 Tage** lang aufbewahrt.
- Datenschutz: kurze.url speichert keine vollständigen IP-Adressen und keine Liste einzelner Klicks, nur Tageswerte.

## Eigene Domain

Ohne eigene Domain laufen eure Links über die gemeinsame Domain `go.kurze-url.app`. Ihr könnt auch eine Subdomain eures Vereins verwenden, zum Beispiel `links.verein.de`. Dafür braucht ihr die Rolle Admin und jemanden, der bei eurem Domain-Anbieter DNS-Einträge anlegen kann. Die nackte Domain (`verein.de`) geht nicht.

**Haltet diese Reihenfolge ein:**

1. Öffnet **Eigene Domains**, tragt den **Domainnamen** ein und wählt **Domain hinzufügen**.
2. **Meldet euch beim Betreiber von kurze.url** und wartet auf seine Bestätigung. Er muss die Domain zuerst auf seiner Seite freischalten.
3. Legt bei eurem Domain-Anbieter die beiden Einträge (TXT und CNAME) an, die die App anzeigt. Kopiert die Werte genau.
4. Wählt **Jetzt prüfen**. DNS-Änderungen können einige Stunden dauern.
5. Zeigt der Status **Funktioniert**, könnt ihr beim Anlegen eines Links eure Domain unter **Zieldomain** wählen.

| Meldung | Was zu tun ist |
| --- | --- |
| TXT-Eintrag noch nicht sichtbar | Einige Stunden warten. Bleibt es dabei, den Eintragsnamen prüfen. |
| Wert des TXT-Eintrags stimmt nicht | Den Wert noch einmal aus der App kopieren. |
| Der Hostname erreicht uns noch nicht | Ist Schritt 2 erledigt? Dann den CNAME-Eintrag prüfen. |
| Ein anderer Verein war schneller | Klärt, wer die Domain verwaltet, und meldet euch beim Betreiber. |

Eine Domain könnt ihr erst löschen, wenn keine Links mehr darauf liegen.

## Gesperrte Links (Safe Browsing)

kurze.url prüft die Ziele eurer Links mit **Google Safe Browsing**, einem Dienst, der vor Phishing und Schadsoftware warnt. Meldet Google ein Ziel, wird der Link gesperrt:

- In der Linkliste steht **Gesperrt**, auf der Seite des Links steht der Grund.
- Besucher werden nicht weitergeleitet, sondern sehen eine Warnung oder den Hinweis, dass der Link vorübergehend nicht verfügbar ist.
- Ihr könnt die Sperre nicht selbst abschalten.

Das könnt ihr tun:

1. **Prüft die Zielseite, ohne sie unvorsichtig zu öffnen.** Auch eine eigene Vereinsseite kann gehackt worden sein. Fragt, wer sie betreut.
2. **Ändert das Ziel** auf eine unbedenkliche Seite. Die Sperre ist dann sofort aufgehoben, sofern Google das neue Ziel nicht ebenfalls meldet.
3. **Oder wartet.** Ist die Seite bereinigt oder war die Meldung falsch, gibt kurze.url den Link frei, sobald Google sie nicht mehr meldet. Geprüft wird alle 30 Minuten.
4. Haltet ihr die Warnung für falsch, meldet das an Google. Den Link dazu findet ihr auf der Seite des Links, solange die Warnung angezeigt wird.

Die Prüfung findet nicht alles. Ein nicht gesperrter Link ist keine Garantie, dass das Ziel sicher ist.

## Verlauf

Unter **Verlauf** sehen Admins und Personen mit Eigentumsrecht, wer wann was im Verein geändert hat.
