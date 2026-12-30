// Original BLACK CODEX DIALOG New Year 2027 artwork. See COPYRIGHT.md.
export const ravenStickers = [
  {
    "id": "line-ravenup",
    "emoji": "👍",
    "label": "Одобряю",
    "src": "/stickers/newyear2027/up.webp"
  },
  {
    "id": "line-ravenlove",
    "emoji": "❤️",
    "label": "Люблю",
    "src": "/stickers/newyear2027/love.webp"
  },
  {
    "id": "line-ravenangry",
    "emoji": "😡",
    "label": "Злюсь",
    "src": "/stickers/newyear2027/angry.webp"
  },
  {
    "id": "line-ravensad",
    "emoji": "😢",
    "label": "Грустно",
    "src": "/stickers/newyear2027/sad.webp"
  },
  {
    "id": "line-raventhink",
    "emoji": "🤔",
    "label": "Думаю",
    "src": "/stickers/newyear2027/think.webp"
  },
  {
    "id": "line-ravencool",
    "emoji": "😎",
    "label": "Круто",
    "src": "/stickers/newyear2027/cool.webp"
  },
  {
    "id": "line-ravenlaugh",
    "emoji": "😂",
    "label": "Смешно",
    "src": "/stickers/newyear2027/laugh.webp"
  },
  {
    "id": "line-ravenshock",
    "emoji": "😱",
    "label": "Шок",
    "src": "/stickers/newyear2027/shock.webp"
  },
  {
    "id": "line-ravensleep",
    "emoji": "😴",
    "label": "Спокойной ночи",
    "src": "/stickers/newyear2027/sleep.webp"
  },
  {
    "id": "line-ravengift",
    "emoji": "🎁",
    "label": "Подарок",
    "src": "/stickers/newyear2027/gift.webp"
  },
  {
    "id": "line-raventree",
    "emoji": "🎄",
    "label": "С Новым годом",
    "src": "/stickers/newyear2027/tree.webp"
  },
  {
    "id": "line-raventoast",
    "emoji": "🥂",
    "label": "За BLACK CODEX",
    "src": "/stickers/newyear2027/toast.webp"
  }
] as const;
export function ravenSticker(id:string){return ravenStickers.find(s=>s.id===id)}
