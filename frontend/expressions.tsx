import React,{useEffect,useRef,useState} from 'react';
import {packs,Sticker,stickerLabel,stickerEmoji} from './lineStickers';
import './expressions.css';
export {Sticker,stickerLabel};

// Curated local search catalogue. Do not split emoji sequences into code points.
const catalogue=`Лица
😀 улыбка радость smile happy
😃 счастье радость grin smile
😄 смех радость laugh happy
😁 улыбка зубы grin smile
😆 смех laugh
😅 пот смех sweat
😂 смех слёзы tears joy laugh lol
🤣 хохот смех rofl laugh
🙂 улыбка smile
🙃 вверх ногами upside down
😉 подмигивание wink
😊 улыбка скромность blush smile
😇 ангел angel
🥰 любовь сердечки love hearts
😍 влюблённость глаза сердце love heart eyes
😘 поцелуй kiss
😋 вкусно yum tasty
😛 язык tongue
🤪 дурачусь crazy
🤔 думаю мысль think
🤨 бровь сомнение doubt
🧐 монокль monocle
😎 очки круто cool sunglasses
🥳 праздник party
🤩 восторг звёзды star
🥺 прошу please
😐 нейтрально neutral
😏 ухмылка smirk
🙄 глаза закатывает roll eyes
😬 неловко grimace
😮 удивление вау wow surprised
😱 ужас страх scream
😢 грусть слеза sad cry
😭 плачу слёзы cry
😡 злость гнев angry
🤯 шок взрыв mind blown
😴 сон спать sleep
🥱 зевота yawn
🤒 болезнь температура fever
🤧 простуда чих sneeze
🤫 тишина quiet
🤭 смущение giggle
🫠 таю melt
🫡 честь салют salute
Жесты
👍 палец вверх класс да лайк like yes thumbs up
👎 палец вниз нет dislike thumbs down
👏 аплодисменты браво clap
🙌 ура руки hooray hands
🙏 спасибо прошу pray thanks
🤝 рукопожатие договорились handshake
👋 привет пока рука wave hello
👌 ок отлично ok
✌️ победа мир victory peace
🤞 удача fingers crossed
💪 сила бицепс strong muscle
🤘 рок rock
✋ стоп рука stop hand
✍️ пишу write
👀 глаза вижу eyes look
🙋 вопрос рука ask
🤷 не знаю shrug
🤦 рука лицо facepalm
🧑‍💻 программист developer coder
👩‍💻 разработчица programmer woman coder
👨‍💻 разработчик man programmer coder
👨‍👩‍👧‍👦 семья family
👍🏻 светлая кожа лайк thumbs up light
👍🏼 светлая кожа лайк thumbs up medium light
👍🏽 смуглая кожа лайк thumbs up medium
👍🏾 тёмная кожа лайк thumbs up medium dark
👍🏿 тёмная кожа лайк thumbs up dark
Символы
❤️ сердце любовь красное heart red love
🧡 сердце оранжевое heart orange
💛 сердце жёлтое heart yellow
💚 сердце зелёное heart green
💙 сердце синее heart blue
💜 сердце фиолетовое heart purple
🖤 сердце чёрное heart black
🤍 сердце белое heart white
💔 сердце разбито broken heart
❤️‍🔥 сердце в огне heart fire
💕 сердца hearts
💯 сто процентов hundred
🔥 огонь круто fire hot
✨ искры блеск sparkles
⭐ звезда star
💥 взрыв boom
✅ готово галочка check done
❌ крест ошибка cross error
❓ вопрос question
❗ восклицание важно exclamation
⚠️ внимание warning
💤 сон sleep
🎉 праздник хлопушка поздравляю party celebration
🎁 подарок gift
🎂 торт день рождения birthday cake
🎈 шар balloon
🏆 кубок победа trophy
🇷🇺 россия флаг russia flag
🇰🇿 казахстан флаг kazakhstan flag
🇦🇲 армения флаг armenia flag
🇧🇾 беларусь флаг belarus flag
Природа
🐱 кот кошка котик cat kitty
🐶 собака пёс dog puppy
🐭 мышь mouse
🐹 хомяк hamster
🐰 заяц кролик bunny rabbit
🦊 лиса fox
🐻 медведь bear
🐼 панда panda
🐸 лягушка frog
🐧 пингвин penguin
🐵 обезьяна monkey
🙈 не вижу обезьяна monkey
🐣 цыплёнок chick
🦉 сова owl
🐺 волк wolf
🐝 пчела bee
🦋 бабочка butterfly
🐙 осьминог octopus
🐟 рыба fish
🦄 единорог unicorn
🌹 роза цветок rose
🌻 подсолнух sunflower
🌲 ёлка дерево tree
🌱 росток seedling
☀️ солнце sun
🌙 луна ночь moon
🌈 радуга rainbow
⚡ молния lightning
❄️ снег снежинка snow
☔ дождь зонт rain
🌊 волна wave
🌍 земля мир earth
Еда
☕ кофе чай coffee tea
🍵 чай tea
🥛 молоко milk
🍎 яблоко apple
🍌 банан banana
🍉 арбуз watermelon
🍓 клубника strawberry
🍕 пицца pizza
🍔 бургер burger
🍟 картошка fries
🍿 попкорн popcorn
🍣 суши sushi
🍜 лапша ramen
🍰 пирожное cake
🍪 печенье cookie
🍫 шоколад chocolate
Предметы
🚀 ракета полёт rocket
🚗 машина car
✈️ самолёт plane fly
🚂 поезд train
🚲 велосипед bike
🏠 дом home house
🎮 игра геймпад game
🎧 наушники музыка headphones
🎤 микрофон microphone
🎵 музыка music
🎬 кино movie
📷 камера фото camera
📱 телефон phone
💻 ноутбук компьютер laptop computer
⌨️ клавиатура keyboard
🤖 робот robot
💡 идея лампа idea
📌 кнопка закрепить pin
📎 скрепка файл clip
📚 книги books
📝 заметка note
📅 календарь calendar
⏰ будильник часы alarm
📞 звонок call
✉️ письмо mail
🔔 звонок уведомление bell
🔒 замок lock
🔑 ключ key
🔍 поиск search
🛠️ инструменты tools
⚽ футбол football
🎯 цель target`;
const groups:{name:string;ids:string[]}[]=[];
const index=new Map<string,string>();
for(const row of catalogue.split('\n')){
  const split=row.indexOf(' ');
  if(split<0){groups.push({name:row,ids:[]});continue}
  const value=row.slice(0,split);
  groups[groups.length-1].ids.push(value);
  index.set(value,row);
}
function norm(s:string){return s.trim().toLowerCase().replaceAll('ё','е').replaceAll('\ufe0f','')}

type PickerProps={
  mode:'emoji'|'stickers';userId:number;onClose:()=>void;
  onEmoji:(value:string)=>void;onSticker:(id:string)=>Promise<void>;
};
function getRecent(key:string,allowed:Set<string>):string[]{
  try {
    const data:unknown=JSON.parse(localStorage.getItem(key)||'[]');
    return Array.isArray(data)?[...new Set(data.filter(x=>typeof x==='string'&&allowed.has(x)))].slice(0,12):[];
  }catch{return []}
}
export function ExpressionPicker(props:PickerProps){
  return <Panel {...props} key={props.userId+':'+props.mode}/>;
}
function Panel({mode,userId,onEmoji,onSticker,onClose}:PickerProps){
  const emoji=mode==='emoji';
  const title=emoji?'Эмодзи':'Стикеры';
  const key='dialog:expressions:v1:'+userId+':'+mode;
  const source=emoji?groups:packs;
  const [recent,R]=useState<string[]>(()=>getRecent(key,new Set(source.flatMap(g=>g.ids))));
  const [query,Q]=useState(''),[category,C]=useState(''),[preview,P]=useState('');
  const [busy,B]=useState(false),[error,E]=useState('');
  const scroll=useRef<HTMLDivElement>(null);
  const mounted=useRef(false);
  useEffect(()=>{mounted.current=true;return()=>{mounted.current=false}},[]);
  useEffect(()=>{if(scroll.current)scroll.current.scrollTop=0},[category,query]);
  function remember(id:string){
    const latest=getRecent(key,new Set(source.flatMap(g=>g.ids)));
    const next=[id,...(latest.length?latest:recent).filter(x=>x!==id)].slice(0,12);
    try{localStorage.setItem(key,JSON.stringify(next))}catch{/* Session-only if storage is blocked. */}
    if(mounted.current)R(next);
  }
  async function send(){
    if(!preview||busy)return;
    B(true);E('');
    try{
      await onSticker(preview);
      remember(preview);
      if(mounted.current)onClose();
    }catch{if(mounted.current)E('Не удалось отправить стикер. Проверьте соединение и права в чате.')}
    finally{if(mounted.current)B(false)}
  }
  const recentSet={name:'Недавние',ids:recent};
  const choices=recent.length?[recentSet,...source]:source;
  const terms=norm(query).split(/\s+/).filter(Boolean);
  const visible=terms.length?[{name:'Результаты',ids:[...index.keys()].filter(id=>terms.every(t=>norm(index.get(id)!).includes(t)))}]:
    category?choices.filter(group=>group.name===category):
    choices.map(group=>group===recentSet?group:{...group,ids:group.ids.filter(id=>!recent.includes(id))});
  return <section className="expression-picker" role="region" aria-label={title}>
    <div className="xp-line">
      <strong>{title}</strong>
      <select aria-label={emoji?'Категория эмодзи':'Набор стикеров'} value={category} disabled={busy}
        onChange={e=>{C(e.target.value);Q('');P('');E('')}}>
        <option value="">{emoji?'Все категории':'Все наборы'}</option>
        {choices.map(g=><option key={g.name} value={g.name}>{g.name}</option>)}
      </select>
      <button type="button" aria-label={'Закрыть панель «'+title+'»'} onClick={onClose}>
        <svg width="16" height="16" viewBox="0 0 16 16" stroke="currentColor" fill="none" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true"><path d="M3 3l10 10M13 3L3 13"/></svg>
      </button>
    </div>
    {emoji&&<input autoFocus type="search" aria-label="Поиск эмодзи" placeholder="Поиск эмодзи" value={query} onChange={e=>{Q(e.target.value);C('')}}/>}
    <div className="xp-scroll" ref={scroll}>
      {!visible.some(g=>g.ids.length>0)&&<p role="status">Ничего не найдено</p>}
      {visible.map(g=>g.ids.length>0&&<section key={g.name} aria-label={g.name}>
        <h4>{g.name}</h4>
        <div className={emoji?'xp-icons':'xp-sets'}>
          {g.ids.map(id=><button key={id} type="button" disabled={busy}
            aria-label={emoji?id:stickerLabel(id)} aria-pressed={emoji?undefined:preview===id}
            title={emoji?index.get(id)?.split(/[a-z]/)[0].trim():stickerLabel(id)}
            onClick={()=>{if(emoji){onEmoji(id);remember(id)}else{P(id);E('')}}}>
            {emoji?id:<><Sticker id={id}/>{stickerEmoji(id)&&<span className="xp-sticker-emoji" aria-hidden="true">{stickerEmoji(id)}</span>}</>}
          </button>)}
        </div>
      </section>)}
    </div>
    {!emoji&&preview&&<div className="xp-preview">
      <Sticker id={preview}/>
      <div><strong>{stickerLabel(preview)}</strong>
        <button type="button" disabled={busy} onClick={()=>void send()}>{busy?'Отправка…':'Отправить стикер'}</button>
      </div>
    </div>}
    {error&&<p role="alert">{error}</p>}
  </section>;
}
