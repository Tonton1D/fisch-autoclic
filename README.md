# Fisch AutoClic

Outil de pêche pour Fisch sur Roblox, Windows 10/11 64 bits.

**[Télécharger Fisch-AutoClic.exe](https://github.com/Tonton1D/fisch-autoclic/releases/latest/download/Fisch-AutoClic.exe)** : à faire une seule fois, l'appli se met ensuite à jour toute seule. Le mode d'emploi est dans [LISEZ-MOI.txt](LISEZ-MOI.txt).

- F6 : lance la ligne (maintient le clic, puis lâche), fait le shake, te laisse remonter le poisson, puis relance.
- F7 : shake seul, jusqu'à la remontée.
- F4 : cages à crabe, maintient la touche E, lâche, recommence. La durée se règle.
- F8 : quitter.

Le shake se fait à la souris : l'appli repère le bouton SHAKE à l'écran et clique dessus, sans toucher au clavier.
L'ancien mode clavier reste disponible ; il demande « UI Navigation Toggle » dans les réglages Roblox.
La remontée est repérée en regardant l'écran. L'appli ne lit ni ne modifie le jeu, et n'envoie rien si Roblox n'est pas devant. Si le joueur va sur une autre fenêtre, elle attend 5 secondes sans geste puis remet Roblox devant.

L'appli cherche la dernière release au lancement, vérifie son empreinte SHA-256, s'installe et redémarre.

Les macros peuvent entraîner un ban : vérifie les règles de Fisch et de Roblox.

## Compiler sous Windows

Installe Go (go.dev), ouvre un terminal dans ce dossier, puis :

    go build -ldflags "-s -w -H windowsgui -X main.Version=0.0.0" -o Fisch-AutoClic.exe .

Cette version d'essai n'est pas reliée aux mises à jour : elle ne risque pas d'être remplacée par la version publiée.

`rsrc_windows_amd64.syso` contient l'icône : laisse-le à côté du code.

## Les fichiers

- `main.go` : la fenêtre, les boutons, les réglages
- `clic.go` : le déroulé de la pêche (lancer, shake, remontée, relance)
- `objets.go` : suivre la barre d'objets pour voir vite la fin de la prise et les lancers ignorés
- `poisson.go` et `lecture.go` : lire le message de prise avec la lecture de texte de Windows et compter un poisson (`poissonSuivi`) ; le total est gardé dans `%APPDATA%\FischAutoClic\poissons.json`
- `guet.go` : savoir quand la ligne n'est plus à l'eau et qu'il faut relancer
- `roblox.go` : trouver Roblox, le mettre devant, placer la souris, copier l'écran
- `shake.go` : repérer le bouton SHAKE dans l'image
- `remontee.go` : repérer la barre de remontée dans l'image
- `maj.go` : mises à jour depuis GitHub
- `win.go` : appels Windows et dessin
- `*_test.go` : tests des deux détections (avec des captures d'écran), des mises à jour et des appels Windows
- `winres/` et `build.sh` : icône et compilation sous Linux

## Publier une version

Une fois les modifications envoyées sur `main`, pose une étiquette avec un numéro plus grand que le précédent :

    git tag v1.4.9
    git push origin v1.4.9

GitHub lance les tests, fabrique le `.exe` et le publie (`.github/workflows/publier.yml`). Si les tests échouent, rien n'est publié.
Les applis installées regardent au lancement, puis toutes les 3 heures.
