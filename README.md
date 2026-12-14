# arch-ops-snapshots

TUI leve para snapshots Btrfs no Arch Linux + Hyprland. Detecta `snapper` ou
`timeshift`, lista os snapshots e permite criar, apagar e ver as instruções de
rollback.

- Bubble Tea (Elm), Lip Gloss e Bubbles.
- Apenas cores ANSI 16: herda o tema do terminal (Tokyo Night, Catppuccin, Gruvbox, Nord, Pywal…).
- Lista e ações usam `pkexec` ou `sudo`. O terminal é liberado para a senha e volta em seguida.
- Sem snapper nem timeshift, a tela explica o que instalar.

## Compilar e instalar

Precisa de Go 1.24.2 ou mais novo.

```sh
make build                 # gera bin/arch-ops-snapshots
make install               # instala em /usr/local/bin (pede sudo)
make install PREFIX=$HOME/.local   # instala em ~/.local/bin
make run
```

Dependências de sistema: `snapper` (extra) ou `timeshift` (AUR).

## Atalhos

| Tecla | Ação |
| --- | --- |
| `n` | criar snapshot (pede a descrição) |
| `d` | apagar o snapshot selecionado |
| `i` | instruções seguras de rollback |
| `j`/`k`, setas | navegar |
| `g`/`G` | topo / fim |
| `/` | filtrar por tipo, data ou descrição |
| `R` | recarregar (com elevação quando necessário) |
| `Esc` | limpar filtro, fechar diálogo |
| `y`/`n` | confirmar / cancelar |
| `q`, `Ctrl+C` | sair |

## Hyprland

```ini
windowrulev2 = float, class:^(arch-ops-snapshots)$
windowrulev2 = size 1000 650, class:^(arch-ops-snapshots)$
windowrulev2 = center, class:^(arch-ops-snapshots)$
windowrulev2 = suppressevent maximize, class:^(arch-ops-snapshots)$

bind = SUPER SHIFT, B, exec, foot -a arch-ops-snapshots -e arch-ops-snapshots
```

Para Alacritty, use `alacritty --class arch-ops-snapshots -e arch-ops-snapshots`.
O valor de `class:` precisa ser igual ao app-id do terminal.

Se a sua versão do Hyprland avisar que `windowrulev2` é antigo, use a sintaxe
equivalente dela; os nomes das regras são os mesmos.

## Waybar

Em `~/.config/waybar/config`:

```json
"custom/arch-ops-snapshots": {
    "format": "󰁯",
    "tooltip": true,
    "tooltip-format": "arch-ops snapshots",
    "on-click": "foot -a arch-ops-snapshots -e arch-ops-snapshots"
}
```

Inclua `"custom/arch-ops-snapshots"` em `modules-right` (ou `modules-left`).
No `style.css`:

```css
#custom-arch-ops-snapshots {
    padding: 0 10px;
    color: @foreground;
}

#custom-arch-ops-snapshots:hover {
    background: @background-alt;
}
```

Troque `@foreground` e `@background-alt` pelas cores do seu tema.
