# Szybkie dodawanie wydatku z iPhone'a (Skrót / Shortcuts)

Ten dokument opisuje, jak zbudować na iPhonie skrót, który po jednym dotknięciu pyta o **Kategorię**, **Kwotę (PLN)** i **Tytuł**, a następnie dodaje wydatek w ezBookkeeping działającym na Twoim serwerze (LAN / Tailscale).

Skrót korzysta z trzech prostych endpointów tego forka (poza nimi działa zwykły token API z upstreamu):

| Metoda | Adres | Co zwraca / robi |
|---|---|---|
| GET | `/api/v1/shortcuts/expense_categories.json` | lista podkategorii wydatków jako `"Rodzic / Podkategoria"` (w kolejności z aplikacji, bez ukrytych) |
| GET | `/api/v1/shortcuts/accounts.json` | lista kont jako `"Gotówka (PLN)"` (widoczne konta, które mogą przyjąć wydatek) |
| POST | `/api/v1/shortcuts/expense.json` | dodaje wydatek, zwraca `{"id": "...", "message": "Dodano wydatek: ..."}` |

Odpowiedzi mają zwykły format API ezBookkeeping: `{"success": true, "result": ...}`, a przy błędzie `{"success": false, "errorCode": ..., "errorMessage": "..."}`. Komunikaty błędów tych endpointów są po polsku i nadają się do wyświetlenia wprost.

## 1. Włączenie tokenów API na serwerze

Tokeny API są domyślnie wyłączone. Nazwa zmiennej środowiskowej to `EBK_<SEKCJA>_<KLUCZ>` wielkimi literami, czyli dla `[security] enable_api_token`:

```
EBK_SECURITY_ENABLE_API_TOKEN=true
```

Docker:

```bash
docker run -d --name ezbookkeeping -p 8080:8080 \
  -e EBK_SECURITY_ENABLE_API_TOKEN=true \
  -v ezbookkeeping-data:/ezbookkeeping/data \
  ezbookkeeping-fork
```

(albo `environment:` w `docker-compose.yml`, albo `enable_api_token = true` w sekcji `[security]` pliku `conf/ezbookkeeping.ini`). Po zmianie uruchom kontener ponownie.

## 2. Wygenerowanie tokenu

Token generuje się w wersji **desktopowej** (przeglądarka na komputerze):

1. Zaloguj się do ezBookkeeping.
2. **Ustawienia** → **Bezpieczeństwo** → sekcja **Urządzenia i sesje**.
3. Kliknij **Wygeneruj token** (przycisk jest widoczny tylko gdy tokeny API są włączone).
4. **Typ tokenu**: **Token API**.
5. **Czas wygaśnięcia**: np. **Bez wygaśnięcia** (lub wybrany okres, np. 365 dni).
6. **Aktualne hasło**: wpisz swoje hasło, kliknij **Generuj**.
7. Kliknij **Kopiuj** i wklej token w bezpieczne miejsce (np. menedżer haseł). Zamknij przyciskiem **Zamknij**.

Zasady:

- **Jeden token na osobę / urządzenie** – wygeneruj osobny dla każdego telefonu.
- Token można w każdej chwili unieważnić: na tej samej liście **Urządzenia i sesje** znajdź wpis typu token API i kliknij **Wyloguj**.

## 3. Adres serwera

- **LAN**: `http://<ip-serwera>:8080`, np. `http://192.168.1.20:8080`
- **Tailscale**: `http://<maszyna>.<tailnet>.ts.net:8080` albo adres `100.x.y.z`, np. `http://100.101.102.103:8080`

Skróty na iOS wysyłają zapytania HTTP do adresów lokalnych (LAN / Tailscale) bez problemu, więc zwykłe `http://` wystarczy. Przy pierwszym uruchomieniu iOS zapyta o zgodę na dostęp do sieci lokalnej – zezwól.

W dalszej części `ADRES` oznacza jeden z powyższych adresów, a `TOKEN` – skopiowany token.

## 4. Budowa skrótu (iOS 17/18)

Otwórz aplikację **Skróty** (Shortcuts) → **+** (nowy skrót) → nazwij np. „Wydatek”. Dodawaj akcje w tej kolejności (wyszukuj je po nazwie w polu „Szukaj akcji”).

Skrót pyta najpierw o **kategorię**, a potem o **podkategorię**. Gdy kategoria ma tylko jedną podkategorię, iOS wybiera ją sam i od razu przechodzi do kwoty.

1. **Pobierz zawartość adresu URL** (Get Contents of URL)
   - URL: `ADRES/api/v1/shortcuts/expense_category_tree.json`
   - Rozwiń „Pokaż więcej” (Show More) → Metoda: **GET**
   - Nagłówki (Headers) → **Dodaj nowy nagłówek**: klucz `Authorization`, wartość `Bearer TOKEN` (słowo `Bearer`, spacja, token).
2. **Pobierz wartość słownika** (Get Dictionary Value) – **Wartość** dla klucza `result.categories` z *Zawartości adresu URL*. (Lista kategorii w kolejności z aplikacji.)
3. **Wybierz z listy** (Choose from List) – lista: wynik kroku 2; prompt `Kategoria`.
4. **Pobierz wartość słownika** – klucz `result.subcategories` z *Zawartości adresu URL* (z kroku 1 – stuknij pole i wybierz tę zmienną ręcznie).
5. **Pobierz wartość słownika** – klucz: zmienna *Wybrany element* z kroku 3, słownik: wynik kroku 4. (Lista podkategorii wybranej kategorii.)
6. **Wybierz z listy** – lista: wynik kroku 5; prompt `Podkategoria`.
7. **Zapytaj o dane wejściowe** (Ask for Input) – Typ danych: **Liczba** (Number), Pytanie: `Kwota (PLN)`.
   - Uwaga: pole liczbowe używa separatora z ustawień regionalnych iPhone'a (u Ciebie przecinek) – serwer przyjmie zarówno `12,50`, jak i `12.50`.
8. **Zapytaj o dane wejściowe** (Ask for Input) – Typ: **Tekst** (Text), Pytanie: `Tytuł`.
9. **Pobierz zawartość adresu URL** (Get Contents of URL)
   - URL: `ADRES/api/v1/shortcuts/expense.json`
   - Metoda: **POST**
   - Nagłówki:
     - `Authorization`: `Bearer TOKEN`
     - `X-Timezone-Name`: `Europe/Warsaw`
   - Treść żądania (Request Body): **JSON**, pola (wszystkie typu **Tekst**):
     - `amount` – *Podana wartość* z kroku 7 (kwota),
     - `title` – *Podana wartość* z kroku 8 (tytuł),
     - `category` – *Wybrany element* z kroku 3 (kategoria),
     - `subcategory` – *Wybrany element* z kroku 6 (podkategoria),
     - (opcjonalnie) `account` – stała nazwa konta, patrz sekcja 6.
10. **Pobierz wartość słownika** – klucz `result.message` z *Zawartości adresu URL* (z kroku 9).
11. **Pokaż powiadomienie** (Show Notification) – treść: wynik kroku 10.

Wariant jednopoziomowy (jedna lista „Kategoria / Podkategoria”) nadal działa: w kroku 1 użyj `expense_categories.json`, w kroku 2 klucza `result`, pomiń kroki 4–6 i nie wysyłaj pola `subcategory`.

Zapis czasu: serwer używa „teraz” oraz strefy z nagłówka `X-Timezone-Name`; bez nagłówka użyje strefy serwera.

### Obsługa błędów

Gdy serwer odrzuci żądanie (zły token, błędna kwota itd.), odpowiedź nie ma klucza `result`, tylko `errorMessage`. Najprościej dodać po kroku 9 instrukcję **Jeśli** (If):

1. **Pobierz wartość słownika** – klucz `errorMessage` z *Zawartości adresu URL* (krok 9).
2. **Jeśli** (If) ta wartość **ma dowolną wartość** (has any value):
   - **Pokaż alert** (Show Alert) lub **Pokaż powiadomienie** z treścią `errorMessage`,
   - **Zatrzymaj skrót** (Stop This Shortcut).
3. **Koniec Jeśli** (End If), a dopiero potem kroki 10–11.

Typowe komunikaty: „Nieprawidłowa kwota – użyj np. 12,50 lub 1234”, „Kwota może mieć maksymalnie 2 miejsca po przecinku”, „Nie znaleziono kategorii wydatku o podanej nazwie”. Błędy autoryzacji (np. nieprawidłowy token albo wyłączone tokeny API) pochodzą z ogólnego mechanizmu aplikacji i są po angielsku.

## 5. Zasady działania endpointu `expense.json`

Treść żądania (JSON):

| Pole | Wymagane | Opis |
|---|---|---|
| `amount` | tak | tekst lub liczba: `"12,50"`, `"12.50"`, `12.5`, `"1 234,56"`, `"1234"`. Musi być > 0, maks. 2 miejsca po przecinku |
| `title` | tak | 1–255 znaków (po przycięciu spacji), trafia do komentarza transakcji |
| `category` | nie | `"Rodzic / Podkategoria"` dokładnie jak z listy, albo nazwa podkategorii unikalna wśród kategorii wydatków (bez rozróżniania wielkości liter). Brak = pierwsza kategoria z listy |
| `subcategory` | nie | nazwa podkategorii; gdy podana, łączona z `category` w `"Kategoria / Podkategoria"`. Bez niej `category` może być też samą nazwą kategorii, jeśli ma ona dokładnie jedną widoczną podkategorię |
| `account` | nie | nazwa konta z `(WALUTA)` lub bez. Brak = domyślne konto użytkownika (jeśli ustawione i możliwe do użycia), inaczej pierwsze konto z listy kont |

Transakcja jest tworzona tą samą ścieżką co zwykłe dodawanie (walidacja, aktualizacja salda), jako typ **Wydatek**, bez tagów i zdjęć. Przykładowa odpowiedź:

```json
{"success": true, "result": {"id": "123456789", "message": "Dodano wydatek: 12,50 PLN – Kawa (Jedzenie / Kawiarnia) z konta Gotówka"}}
```

## 6. Opcjonalnie: wybór konta

Przed krokiem 9 (POST) dodaj:

- **Pobierz zawartość adresu URL**: `ADRES/api/v1/shortcuts/accounts.json` (nagłówek `Authorization`),
- **Pobierz wartość słownika** `result`,
- **Wybierz z listy** z promptem `Konto`,

a w treści JSON kroku 9 dodaj pole `account` (Tekst) = *Wybrany element* z tej listy. Bez tego użyte zostanie konto domyślne.

## 7. Uruchamianie jednym dotknięciem

- **Ekran początkowy**: w edytorze skrótu ikona „i” / **Udostępnij** → **Dodaj do ekranu początkowego** (Add to Home Screen).
- **Przycisk czynności** (Action Button, iPhone 15 Pro i nowsze): **Ustawienia** → **Przycisk czynności** → **Skrót** → wybierz „Wydatek”.
- **Stuknięcie w tył** (Back Tap): **Ustawienia** → **Dostępność** → **Dotyk** → **Stuknięcie w tył** → **Dwa/Trzy stuknięcia** → przewiń do sekcji **Skróty** i wybierz „Wydatek”.
- Można też wywołać przez Siri: „Hej Siri, Wydatek”.

### Udostępnianie rodzinie

W edytorze skrótu: **Udostępnij** → **Kopiuj link iCloud**. Osoba, która dostanie link, dodaje skrót do swojej biblioteki i **wkleja własny token** (swój z własnego konta ezBookkeeping, nie Twój) w nagłówkach obu akcji „Pobierz zawartość adresu URL”. Najwygodniej przed udostępnieniem zastąpić token tekstem „WKLEJ_TOKEN”.

## 8. Testowanie z komputera (curl)

```bash
URL=http://192.168.1.20:8080
TOKEN='wklej_token'

# lista kategorii (płaska)
curl -s -H "Authorization: Bearer $TOKEN" "$URL/api/v1/shortcuts/expense_categories.json"

# kategorie dwupoziomowo (dla skrótu z wyborem kategoria → podkategoria)
curl -s -H "Authorization: Bearer $TOKEN" "$URL/api/v1/shortcuts/expense_category_tree.json"
# {"success":true,"result":{"categories":["Jedzenie","Dom"],"subcategories":{"Jedzenie":["Sklep","Kawiarnia"],"Dom":["Rachunki"]}}}

# lista kont
curl -s -H "Authorization: Bearer $TOKEN" "$URL/api/v1/shortcuts/accounts.json"

# dodanie wydatku (pierwsza kategoria i konto domyślne)
curl -s -X POST "$URL/api/v1/shortcuts/expense.json" \
  -H "Authorization: Bearer $TOKEN" -H "X-Timezone-Name: Europe/Warsaw" \
  -H "Content-Type: application/json" \
  -d '{"amount": "12,50", "title": "Kawa"}'

# z kategorią (pełna ścieżka lub unikalna nazwa podkategorii) i kontem
curl -s -X POST "$URL/api/v1/shortcuts/expense.json" \
  -H "Authorization: Bearer $TOKEN" -H "X-Timezone-Name: Europe/Warsaw" \
  -H "Content-Type: application/json" \
  -d '{"amount": 1234, "title": "Zakupy", "category": "Jedzenie", "subcategory": "Sklep", "account": "Gotówka"}'
```

## 9. Bezpieczeństwo

- **Token API daje pełny dostęp do API w ramach danych jego właściciela** (odczyt i zapis transakcji, kont itd.), nie tylko do dodawania wydatków. Traktuj go jak hasło: nie wklejaj go publicznie ani do udostępnianych skrótów.
- Ogranicz źródła żądań ustawieniem `api_token_allowed_remote_ips` w sekcji `[security]` (env: `EBK_SECURITY_API_TOKEN_ALLOWED_REMOTE_IPS`), np. do adresu/podsieci telefonu w LAN lub Tailscale (`100.64.0.0/10`).
- **Uwaga na Dockera**: przy mapowaniu portów (`-p 8080:8080`) aplikacja może widzieć jako adres klienta **adres bramy Dockera** (np. `172.17.0.1`), a nie IP telefonu. Zanim włączysz ograniczenie, sprawdź w logach aplikacji, jaki adres widzi dla żądań z telefonu, i dopiero wtedy wpisz właściwy zakres – inaczej zablokujesz sobie dostęp.
- Nie wystawiaj portu serwera do internetu; korzystaj z LAN lub Tailscale.
- Unieważnienie tokenu: **Ustawienia → Bezpieczeństwo → Urządzenia i sesje → Wyloguj** przy danym tokenie.
