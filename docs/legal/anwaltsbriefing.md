# Briefing für die anwaltliche Beauftragung

Stand: 31.12.2026. Gehört zu Issue [#202](https://github.com/mheob/kurze-url/issues/202) und enthält die offenen Fragen aus [#199](https://github.com/mheob/kurze-url/issues/199), [#200](https://github.com/mheob/kurze-url/issues/200) und [#201](https://github.com/mheob/kurze-url/issues/201).

> **Diese Datei ist öffentlich.** Name und Anschrift des Betreibers, Namen von Vereinen, Angebote, Honorare und die anwaltlichen Antworten im Wortlaut gehören nicht hierher, sondern in das Anschreiben an die Kanzlei. Was dort zu ergänzen ist, steht in [Abschnitt 8](#8-vor-dem-versand-zu-ergänzen).

Die technischen Angaben sind am Code und an der Projektdokumentation geprüft. Rechtliche Einordnungen sind Annahmen des Projekts und keine Rechtsberatung; sie sollen bestätigt oder korrigiert werden.

## 1. Worum es geht

Kurze URL ist ein Kurzlink-Dienst für deutsche gemeinnützige Vereine. Bevor der erste Verein ihn nutzt, braucht der Dienst anwaltlich erstellte oder geprüfte Texte. Gewünscht sind:

1. ein **Impressum** für den Dienst,
2. eine **Datenschutzerklärung** für den Dienst,
3. ein **Auftragsverarbeitungsvertrag (AVV)** als Muster, das der Betreiber mit jedem Verein schließt,
4. **Antworten auf drei Einzelfragen** (Abschnitt 5), weil sie die Texte prägen.

## 2. Der Dienst in Kürze

- **Betrieb:** Eine gemeinsame Instanz für alle Vereine, betrieben vom Maintainer als privates, quelloffenes Projekt (MIT-Lizenz) ohne Einnahmen. Vereine betreiben den Dienst nicht selbst.
- **Zugang:** Nur auf Einladung. Der Betreiber legt das Team eines Vereins an, der Verein lädt danach seine Mitglieder ein. Eine Selbstregistrierung gibt es nicht.
- **Funktion:** Mitglieder legen Kurzlinks an, auf Wunsch mit Passwort, Ablaufdatum und QR-Code. Wer einen Kurzlink aufruft, wird zur Zieladresse weitergeleitet.
- **Domains:** Kurzlinks laufen über die gemeinsame Domain `go.kurze-url.app` oder über eine eigene Domain des Vereins. Auch dort antwortet technisch der Server des Betreibers.
- **Betroffene Personen:** Vereinsmitglieder mit Konto und Besucher, die einen Kurzlink aufrufen. Besucher haben kein Konto und in der Regel keinen Kontakt zum Betreiber.

**Annahme zu den Rollen:** Für Konten, Links und Mitglieder ist der Verein Verantwortlicher und der Betreiber Auftragsverarbeiter (Art. 28 DSGVO). Für die Klickstatistik ist das offen (Frage 2). Der AVV wird außerhalb der Anwendung geschlossen, bevor der Betreiber das Team anlegt; die Anwendung speichert dazu nichts.

## 3. Welche Daten verarbeitet werden

### Mitglieder

| Daten | Zweck | Speicherdauer |
| --- | --- | --- |
| E-Mail-Adresse, Teamzugehörigkeit, Rolle | Konto, Anmeldung per E-Mail-Link (kein Passwort), Rechte | Keine automatische Frist |
| Links: Zieladresse, Kurzname, Ersteller, Einstellungen | Kernfunktion | Bis zur Löschung des Links |
| Passwort eines Links | Zugangsschutz | Nur als Argon2id-Hash, bis es entfernt oder der Link gelöscht wird |
| Änderungsprotokoll: wer hat wann was geändert; bei Einladungen und Aufnahmen auch die E-Mail-Adresse des Mitglieds | Nachvollziehbarkeit im Verein | **Zwei Jahre**, danach automatische Löschung |

Eine Zieladresse oder ein Kurzname kann selbst personenbezogen sein, etwa wenn ein Name darin steht.

### Besucher von Kurzlinks

Bei jedem Aufruf verarbeitet der Server IP-Adresse und Browserkennung (User-Agent). **Die Anwendung speichert die IP-Adresse nicht**, sondern leitet daraus zwei Kennungen ab:

| Daten | Zweck | Speicherdauer |
| --- | --- | --- |
| Kennung aus Tag, IP-Adresse und Browserkennung | Eindeutige Besucher je Link und Tag zählen | Rund 25 Stunden (Upstash Redis) |
| Kennung aus der IP-Adresse | Schutz vor Missbrauch (Begrenzung der Aufrufe und Passwortversuche) | Höchstens rund zwei Minuten (Upstash Redis) |
| Tagessummen je Link: Klicks und eindeutige Besucher, aufgeteilt nach Browser, Betriebssystem, Gerätetyp, Land, verweisender Domain, `utm_source`, Bot/Mensch, QR-Code/normal | Statistik für den Verein | **90 Tage**, danach automatische Löschung |

Für die Einordnung wichtig:

- Beide Kennungen sind mit einem geheimen Schlüssel gebildete Hashwerte (HMAC-SHA-256). Der Schlüssel ist dauerhaft derselbe; bei der Besucherkennung wechselt täglich das eingerechnete Datum. Wer den Schlüssel hat, könnte während der Speicherdauer prüfen, ob eine bekannte IP-Adresse mit bekannter Browserkennung einen Link aufgerufen hat. Das Projekt geht deshalb von Pseudonymisierung aus, nicht von Anonymität.
- Die Merkmale werden getrennt summiert, nie kombiniert. Eine Liste einzelner Klicks gibt es nicht. Bei sehr wenigen Klicks kann eine Tagessumme trotzdem auf einer einzelnen Person beruhen.
- Das Land liefert der Hoster Vercel mit der Anfrage; ein weiterer Geolokalisierungsdienst wird nicht abgefragt.
- Der Verein kann die Klickzählung je Link abschalten. Dann entstehen ab diesem Zeitpunkt keine neuen Tagessummen, und die 25-Stunden-Kennung wird für diesen Link nicht mehr gespeichert. Bereits gespeicherte Kennungen laufen nach rund 25 Stunden ab, bestehende Tagessummen nach 90 Tagen.

### Cookies

- **Weiterleitung und Passwortseite** setzen keine Cookies.
- **Die Web-App** setzt Cookies für die Anmeldung sowie für Sprache, Farbschema, zuletzt gewähltes Team und den Zustand der Seitenleiste. Es gibt keine Werbe- oder Analyse-Cookies; Schriften kommen vom eigenen Server.
- **Annahme:** Ein Einwilligungsbanner ist nicht nötig (§ 25 Abs. 2 TDDDG). Bitte bestätigen, auch für die Komfort-Cookies.

## 4. Eingesetzte Dienstleister

| Dienstleister | Aufgabe | Welche Daten | Ort, soweit dokumentiert |
| --- | --- | --- | --- |
| Supabase | Datenbank, Anmeldung | Alle dauerhaft gespeicherten Daten | Frankfurt |
| Vercel | Hosting von API und Web-App | Alle Anfragen einschließlich IP-Adresse; Laufzeitprotokolle für einen Tag | Funktionen in Frankfurt, vorgelagertes Netz weltweit |
| Upstash | Zwischenspeicher (Redis) | Die beiden Besucherkennungen, Linkdaten für höchstens eine Stunde | Noch zu bestätigen |
| Resend | Versand von Anmelde- und Einladungsmails | E-Mail-Adressen, Mailinhalt | Noch zu bestätigen |
| Sentry | Fehlerberichte | Browserkennung, Adresse ohne Suchparameter, Fehlertext; Cookies, übermittelte Inhalte und IP-Adresse entfernt die Anwendung | Noch zu bestätigen |
| Better Stack | Verfügbarkeitsprüfung | Nur Statusabfragen, keine Mitglieder- oder Besucherdaten | Noch zu bestätigen |
| Google Safe Browsing | Prüfung von Zieladressen auf Schadsoftware und Phishing | Nur Hash-Präfixe der Zieladressen (Frage 3) | Noch zu bestätigen |
| GitHub | Ablage der nächtlichen Datenbanksicherungen | Verschlüsselte Sicherungen; GitHub hat den Schlüssel nicht | Noch zu bestätigen |

- **Sicherungen** enthalten auch E-Mail-Adressen und Passwort-Hashes. Aufbewahrt werden 14 tägliche und 12 wöchentliche Stände. Gelöschte Daten bleiben dort also **bis zu rund drei Monate** erhalten.
- **USA-Bezug:** Mehrere Anbieter sind US-Unternehmen, darunter Supabase und Upstash. Eine EU-Region regelt den Speicherort, schließt aber einen Zugriff nach dem US CLOUD Act nicht aus. Das Projekt hat dieses Restrisiko bewusst akzeptiert. Bitte prüfen, wie es in Datenschutzerklärung und AVV darzustellen ist und welche Übermittlungsgrundlage je Anbieter gilt.

## 5. Die drei Einzelfragen

### Frage 1: Braucht die Passwortseite ein eigenes Impressum? ([#199](https://github.com/mheob/kurze-url/issues/199))

**Sachverhalt.** Ist ein Kurzlink geschützt, sieht der Besucher statt der Weiterleitung eine kleine Seite mit Passwortfeld. Sie erscheint unter der Domain des Kurzlinks, also auch unter der eigenen Domain eines Vereins. Gestaltet und betrieben wird sie vom Betreiber. Sie enthält heute weder einen Hinweis auf einen Anbieter noch einen Link zu Impressum oder Datenschutzerklärung.

**Zu klären:**

1. Ist diese Seite ein eigener digitaler Dienst mit Impressumspflicht (§ 5 DDG)?
2. Falls ja: Wessen Impressum gehört dorthin, das des Betreibers, das des Vereins oder beide? Macht es einen Unterschied, ob die gemeinsame Domain oder die Domain des Vereins verwendet wird?
3. Genügt ein Link auf eine zentrale Seite des Betreibers?
4. Muss dort auch auf eine Datenschutzerklärung verwiesen werden, und auf wessen?
5. Gilt dasselbe für die Fehlerseite („Link nicht gefunden“) und die Warnseite bei gesperrten Links?

**Folge für das Projekt:** Je nach Antwort bekommen diese Seiten einen Link, und Vereine müssen eventuell eigene Angaben hinterlegen können.

### Frage 2: Wer ist für die Klickstatistik verantwortlich? ([#200](https://github.com/mheob/kurze-url/issues/200))

**Sachverhalt.** Der Verein entscheidet, den Dienst zu nutzen, legt die Links an, sieht die Statistik und kann die Zählung je Link abschalten; voreingestellt ist sie an. Welche Merkmale erfasst werden, wie Besucher gezählt werden und dass die Daten 90 Tage bleiben, hat der Betreiber festgelegt. Der Verein kann daran nichts ändern.

**Zu klären:**

1. Ist der Betreiber hier Auftragsverarbeiter, gemeinsam mit dem Verein Verantwortlicher (Art. 26 DSGVO) oder allein Verantwortlicher?
2. Reicht ein AVV, oder ist zusätzlich eine Vereinbarung über gemeinsame Verantwortlichkeit nötig?
3. Wer beantwortet Auskunfts- und Löschanfragen von Besuchern? Die Tagessummen lassen sich keiner Person zuordnen. Greift Art. 11 DSGVO, und wie soll eine Antwort lauten?
4. Auf welche Rechtsgrundlage stützt sich die Statistik, und wer muss Besucher wo informieren, obwohl sie sofort weitergeleitet werden?
5. Gilt für die Kennung zum Missbrauchsschutz dieselbe Rollenverteilung?

**Folge für das Projekt:** Die Antwort bestimmt den Aufbau des AVV und die Zuständigkeit in der Datenschutzerklärung.

### Frage 3: Ist ein Hash-Präfix einer Zieladresse personenbezogen? ([#201](https://github.com/mheob/kurze-url/issues/201))

**Sachverhalt.** Der Dienst prüft Zieladressen gegen Google Safe Browsing. Er bildet dazu aus der vereinheitlichten Adresse und Teilen davon SHA-256-Hashwerte und sendet jeweils nur die **ersten vier Bytes**. Den eigentlichen Abgleich macht der eigene Server. Google erhält nie die Adresse selbst und keine Angaben über Besucher, sieht aber die IP-Adresse des Servers, den Zugangsschlüssel des Projekts und den Zeitpunkt.

Geprüft wird beim Anlegen, beim Ändern der Zieladresse und danach etwa täglich, bei gesperrten Links alle 30 Minuten. Bei einem bereits als gefährlich markierten Link kann auch ein Besuch eine erneute Prüfung auslösen; Google erhält dabei ebenfalls nur die Präfixe.

**Aufruf der Zieladresse** (seit 31.12.2026, [Pull Request 241](https://github.com/mheob/kurze-url/pull/241)): Der Server des Betreibers ruft bei jeder dieser Prüfungen zusätzlich die Zieladresse selbst auf und folgt ihren Weiterleitungen, höchstens zehn. So fallen auch gefährliche Seiten hinter einem weiteren Kurzlink auf.

- Der Betreiber der Zielseite, und jeder Weiterleitung danach, sieht die vollständige aufgerufene Adresse, die IP-Adresse des Servers, den Zeitpunkt und die Kennung `KurzeUrlBot/1.0`. Angaben über Besucher erhält er nicht.
- Der Server wertet nur Statuscode und Weiterleitungsziel aus. Den Inhalt der Seite liest und speichert er nicht.
- Google erhält dadurch auch die Hash-Präfixe der Weiterleitungsziele, weiterhin nie eine Adresse.

**Zu klären:**

1. Sind diese Präfixe personenbezogene Daten, für Google oder für den Betreiber? Viele Adressen teilen sich dasselbe Präfix; mehrere Präfixe zusammen können eine bereits bekannte Adresse aber wiedererkennbar machen.
2. Ändert sich die Antwort, wenn die Zieladresse selbst einen Namen enthält?
3. Ist Google hier Auftragsverarbeiter, eigener Verantwortlicher oder keines von beiden?
4. Welche Formulierung empfehlen Sie für die Datenschutzerklärung?
5. Zum Aufruf der Zieladresse: Ist der regelmäßige Aufruf fremder Zielseiten zulässig, und müssen Datenschutzerklärung und AVV ihn nennen? Was gilt, wenn die Zieladresse einen Namen oder einen persönlichen Zugangscode enthält?

**Folge für das Projekt:** Die Antwort entscheidet, wie die Datenschutzerklärung die Prüfung beschreibt und ob Google im AVV als Unterauftragnehmer steht.

## 6. Weitere Punkte zur Prüfung

Diese Punkte stehen in keinem der drei Issues. Sie sind beim Zusammenstellen aufgefallen und betreffen dieselben Texte.

1. **Speicherfristen:** Sind zwei Jahre Änderungsprotokoll mit E-Mail-Adressen, 90 Tage Klickstatistik und drei Monate Sicherungen angemessen begründet?
2. **Austritt und Löschung:** Wird ein Mitglied entfernt, bleiben sein Konto, seine Links und seine Protokolleinträge bestehen. Konten und ganze Teams kann heute nur der Betreiber von Hand löschen. Was müssen AVV und Datenschutzerklärung dazu regeln, auch zum Vertragsende eines Vereins?
3. **Beginn der Pflichten:** Welche Pflichten gelten schon, solange der Dienst öffentlich erreichbar ist, aber noch keinen Verein aufgenommen hat?
4. **Rolle als Vermittlungsdienst:** Ergeben sich aus dem Digital Services Act Pflichten, etwa eine Kontaktstelle oder ein Meldeweg für rechtswidrige Links?
5. **Haftung:** Der Betreiber ist nach heutigem Stand eine Privatperson. Sind Nutzungsbedingungen neben dem AVV sinnvoll?

## 7. Erwartete Ergebnisse

- Impressum und Datenschutzerklärung auf Deutsch, als Text zum Einbau in die Web-App. Die Oberfläche gibt es auch auf Englisch; bitte sagen, ob eine Übersetzung nötig ist und welche Fassung gilt.
- AVV-Muster mit Liste der Unterauftragnehmer und Beschreibung der technischen und organisatorischen Maßnahmen.
- Schriftliche Antworten auf die Fragen 1 bis 3, möglichst mit klarer Empfehlung.
- Hinweis, was sich am Dienst **vor** dem ersten Verein ändern muss und was später folgen kann.
- Hinweis, bei welchen Änderungen (neuer Dienstleister, andere Fristen, offene Registrierung) die Texte erneut zu prüfen sind.

## 8. Vor dem Versand zu ergänzen

Nur im Anschreiben, nicht in dieser Datei:

- [ ] Name, ladungsfähige Anschrift und Kontaktweg des Betreibers
- [ ] Gewünschter Termin und Budgetrahmen, Bitte um ein Angebot
- [ ] Ungefähre Zahl der Vereine und der geplante Start

Im jeweiligen Anbieterkonto nachzusehen:

- [ ] Region von Upstash, Resend, Sentry und Better Stack
- [ ] Abgeschlossene Auftragsverarbeitungsverträge der Dienstleister, mit Vertragspartner und Datum
- [ ] Sentry: Ist „Prevent Storing of IP Addresses“ in beiden Projekten aktiv? Fehlerberichte aus dem Browser gehen direkt an Sentry, das die IP-Adresse dabei sieht.
- [ ] Supabase: Speichert die Anmeldung IP-Adresse und Browserkennung von Mitgliedern in Sitzungen oder Protokollen, und wie lange? Falls ja, fehlt das in Abschnitt 3 und betrifft auch die Sicherungen.

Nach der Beauftragung kommen beauftragte Kanzlei und Datum in Issue #202, die Entscheidungen in #199, #200 und #201. Auch die Issues sind öffentlich: Dort genügt das Ergebnis, nicht das Schreiben der Kanzlei.

## 9. Quellen im Projekt

- [Rechtliche Planung](../planning/08-legal-and-compliance.md)
- [Klickstatistik, Fristen und Änderungsprotokoll](../agents/analytics-and-audit.md)
- [Safe Browsing](../agents/safe-browsing.md)
- [Fehlerberichte und Überwachung](../agents/observability.md)
- [Sicherungen](../superpowers/specs/2026-09-07-backups-design.md)
- [Entscheidung: Zugang nur auf Einladung](../decisions/invitation-only-instance.md)
