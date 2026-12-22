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
  nextSoon: "Kolejny krok (zdjęcie psa i teksty) pojawi się wkrótce.",
  placeholder: "Podgląd projektu",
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
