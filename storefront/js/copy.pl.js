// Every visible string of the customizer page (Polish). Other languages get their own file (track I).

export const copy = Object.freeze({
  brand: "Metal Dogs",
  pageTitle: "Metal Dogs — zaprojektuj koszulkę",
  heading: "Zaprojektuj koszulkę z psem",
  lead: "Wybierz gatunek, a potem projekt, który pasuje do Twojego psa.",
  genreHeading: "Gatunek",
  galleryHeading: "Projekty",
  pickGenre: "Wybierz gatunek, żeby zobaczyć projekty.",
  loading: "Wczytujemy projekty…",
  errorNetwork: "Brak połączenia. Sprawdź internet i spróbuj ponownie.",
  errorServer: "Nie udało się wczytać projektów. Spróbuj ponownie za chwilę.",
  retry: "Spróbuj ponownie",
  empty: "Brak dostępnych projektów.",
  choose: "Wybierz",
  chosen: "Wybrano",
  selectedPrefix: "Wybrano:",
  change: "Zmień",
  placeholder: "Podgląd projektu",
  // Design form (S2)
  teeHeading: "Kolor koszulki",
  teeNone: "Ten projekt nie ma teraz dostępnej koszulki. Wybierz inny.",
  nameLabel: "Imię psa",
  titleLabel: "Napis na dole",
  titleChoose: "Wybierz napis",
  titleOther: "Inne (wpiszę własny)",
  titleCustomLabel: "Twój napis",
  photoHeading: "Zdjęcie psa",
  photoLead: "Wybierz ostre zdjęcie, na którym dobrze widać psa. Możesz je zrobić teraz albo wybrać z galerii.",
  photoHintsPrefix: "Do tego projektu najlepiej pasuje:",
  photoTake: "Zrób zdjęcie",
  photoPick: "Wybierz z galerii",
  photoChange: "Zmień zdjęcie",
  photoPreviewAlt: "Wybrane zdjęcie psa",
  photoMissing: "Dodaj zdjęcie psa.",
  preparing: "Przygotowujemy zdjęcie…",
  uploading: "Wysyłamy zdjęcie…",
  saving: "Zapisujemy projekt…",
  save: "Zapisz projekt",
  fixErrors: "Popraw zaznaczone pola.",
  savedHeading: "Projekt zapisany",
  savedLead: "Następny krok (podgląd nadruku) pojawi się wkrótce.",
  startOver: "Zacznij od nowa",
  // Errors (errors.js keys)
  photoTooLarge: "Zdjęcie jest za duże (maks. 20 MB). Wybierz inne.",
  photoUnsupported: "Tego formatu nie obsługujemy. Wybierz zdjęcie JPG lub PNG.",
  photoUnreadable: "Nie udało się odczytać zdjęcia. Wybierz inne.",
  photoTooSmall: "Zdjęcie jest za małe (co najmniej 256 px z każdej strony). Wybierz większe.",
  photoBusy: "Dużo osób wysyła teraz zdjęcia. Spróbuj ponownie za chwilę.",
  photoFailed: "Nie udało się wysłać zdjęcia. Spróbuj ponownie za chwilę.",
  photoExpired: "Wysłane zdjęcie wygasło. Zapisz projekt jeszcze raz, a wyślemy je ponownie.",
  textMissing: "To pole jest wymagane.",
  textTooLong: "Za długi tekst (najwyżej {max} znaków).",
  textCharset: "Ten tekst zawiera niedozwolone znaki.",
  textCharset_ascii: "Użyj liter bez znaków diakrytycznych, cyfr, spacji lub myślnika.",
  textCharset_latin: "Użyj liter, cyfr, spacji lub myślnika (bez ą, ć, ę, ł, ń, ś, ź, ż).",
  textCharset_latin_polish: "Użyj liter, cyfr, spacji lub myślnika.",
  textBlocked: "Ten tekst zawiera niedozwolone słowo. Zmień go.",
  textNotAnOption: "Wybierz napis z listy.",
  saveFailed: "Nie udało się zapisać projektu. Spróbuj ponownie za chwilę.",
  saveBusy: "Za dużo prób w krótkim czasie. Odczekaj kilka sekund i zapisz ponownie.",
  designMaybeSaved: "Projekt mógł się już zapisać, ale nie dostaliśmy potwierdzenia. Zapisz ponownie, a utworzymy nowy projekt z tym samym zdjęciem.",
  teeUnavailable: "Ten kolor koszulki jest niedostępny. Wybierz inny.",
  templateGone: "Ten projekt nie jest już dostępny. Wybierz inny.",
});

// Tee colour codes (C8): the tee colour, and the ink printed on it.
export const teeLabels = Object.freeze({
  black: "Czarna koszulka, biały nadruk",
  white: "Biała koszulka, czarny nadruk",
});

export const genreLabels = Object.freeze({
  black_metal: "Black metal",
  thrash: "Thrash metal",
  death_metal: "Death metal",
  punk: "Punk",
});

// Pose codes are domain AllowedPoses; "other" has no badge.
export const poseLabels = Object.freeze({
  head_front: "Głowa z przodu",
  head_angle: "Głowa pod kątem",
  full_body_profile: "Cała sylwetka z profilu",
  full_body_front: "Cała sylwetka z przodu",
});

// Hints are free text in the domain: a template author who adds a value adds its label here.
export const backgroundLabels = Object.freeze({
  plain: "Gładkie tło",
});

export const lightingLabels = Object.freeze({
  even: "Równe światło",
  directional: "Światło z boku",
  harsh: "Mocne światło",
});
