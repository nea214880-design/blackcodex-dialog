#!/usr/bin/env python3
"""Targeted real bundled frontend on localhost with synthetic HTTP, no external traffic."""
from argparse import ArgumentParser
from functools import partial
from pathlib import Path
from http.server import ThreadingHTTPServer,SimpleHTTPRequestHandler
from urllib.parse import urlsplit
import os,threading
from playwright.sync_api import sync_playwright,expect
p=ArgumentParser();p.add_argument('dist',type=Path);p.add_argument('--screens',type=Path);args=p.parse_args()
assert (args.dist/'index.html').is_file()
if args.screens:args.screens.mkdir(parents=True,exist_ok=True)
class Quiet(SimpleHTTPRequestHandler):
 def log_message(self,*a):pass
server=ThreadingHTTPServer(('127.0.0.1',0),partial(Quiet,directory=str(args.dist)))
threading.Thread(target=server.serve_forever,daemon=True).start()
ORIGIN=f'http://127.0.0.1:{server.server_port}'
RAVEN='Киберворон · Новый год 2027'
LABELS=['👍 Одобряю','❤️ Люблю','😡 Злюсь','😢 Грустно','🤔 Думаю','😎 Круто','😂 Смешно','😱 Шок','😴 Спокойной ночи','🎁 Подарок','🎄 С Новым годом','🥂 За BLACK CODEX']
ME=dict(id=1,name='Fixture User',username='fixture_user',bio='',email='fixture@example.invalid')
PEER=dict(id=2,name='Fixture Peer',username='fixture_peer',bio='')
T='2026-12-30T00:00:00Z'
def context(browser,w,h,theme,embedded=False,manifest=None,authed=False):
 c=browser.new_context(viewport={'width':w,'height':h},color_scheme=theme)
 if embedded:c.add_init_script('window.dialogDesktop={};')
 msgs=[dict(id=10,from_=2,to=1,text='',createdAt=T,sticker='line-ravenlove'),dict(id=11,from_=1,to=2,text='',createdAt=T,sticker='line-hello')]
 for m in msgs:m['from']=m.pop('from_')
 blocked=[];posts=[];manifest_hits=[]
 def route(r):
  req=r.request;u=req.url
  if not u.startswith(ORIGIN+'/'):
   blocked.append(urlsplit(u).scheme);return r.abort()
  name=urlsplit(u).path
  if name=='/windows-downloads.json':
   manifest_hits.append(name)
   return r.fulfill(status=404,json={}) if manifest is None else r.fulfill(status=200,json=manifest)
  if not name.startswith('/api/'):return r.continue_()
  if name=='/api/me':return r.fulfill(status=200,json=ME) if authed else r.fulfill(status=401,json={})
  if name=='/api/registration-status':return r.fulfill(json={'state':'open'})
  if name=='/api/contacts':return r.fulfill(json={'friends':[PEER],'incoming':[],'outgoing':[],'blocked':[]})
  if name=='/api/chats':return r.fulfill(json=[{'peer':PEER,'last':msgs[-1],'unread':0}])
  if name=='/api/groups':return r.fulfill(json=[])
  if name in ('/api/calls','/api/calls/history'):return r.fulfill(json={'calls':[]})
  if name=='/api/messages/2':
   if req.method=='POST':
    body=req.post_data_json;posts.append(body);m=dict(id=100+len(posts),from_=1,to=2,text='',createdAt=T,sticker=body.get('sticker'));m['from']=m.pop('from_');msgs.append(m)
    return r.fulfill(status=200,json=m)
   return r.fulfill(json=msgs)
  return r.fulfill(json=[])
 c.route('**/*',route)
 if hasattr(c,'route_web_socket'):c.route_web_socket(ORIGIN.replace('http','ws',1)+'/api/ws',lambda ws:None)
 return c,blocked,posts,manifest_hits

def distribution(browser):
 good={'enabled':True,'tag':'v0.8.0-beta.3','portable':'DIALOG-0.8.0-beta.3-Windows-x64-Portable-UNSIGNED.zip','setup':'DIALOG-0.8.0-beta.3-Windows-x64-Setup-UNSIGNED.exe','portableSha256':'a'*64,'setupSha256':'b'*64}
 portable={k:v for k,v in good.items() if k not in ('setup','setupSha256')}
 cases=[('absent',None,False,None),('disabled',{**good,'enabled':False},False,None),('malformed',{**good,'portableSha256':'broken'},False,None),
        ('portable-only',portable,False,'portable'),('wrong-portable-url',{**portable,'portable':'https://example.invalid/x'},False,None),
        ('partial-setup-sha',{**portable,'setupSha256':'b'*64},False,None),('partial-setup-name',{**portable,'setup':good['setup']},False,None),
        ('bad-setup-url',{**good,'setup':'https://example.invalid/x'},False,None),('bad-setup-hash',{**good,'setupSha256':'bad'},False,None),
        ('approved-fixture',good,False,'all'),('embedded-portable',portable,True,None),('embedded-approved',good,True,None)]
 for label,manifest,embedded,show in cases:
  c,blocked,posts,hits=context(browser,1440,900,'dark',embedded=embedded,manifest=manifest);page=c.new_page();errors=[];page.on('pageerror',lambda e: errors.append(type(e).__name__))
  if embedded:page.goto(ORIGIN)
  else:
   with page.expect_response('**/windows-downloads.json'):page.goto(ORIGIN)
  expect(page.get_by_role('heading',name='Вход',exact=True)).to_be_visible(timeout=5000)
  def check():
   if show:
    launch=page.get_by_role('link',name='Открыть в приложении');setup=page.get_by_role('link',name='Скачать Setup x64')
    expect(page.get_by_role('link',name='Скачать Portable x64')).to_have_attribute('href','https://github.com/nea214880-design/blackcodex-dialog/releases/download/v0.8.0-beta.3/'+good['portable'])
    if show=='all':
     expect(launch).to_have_attribute('href','blackcodex-dialog-08://open')
     expect(setup).to_have_attribute('href','https://github.com/nea214880-design/blackcodex-dialog/releases/download/v0.8.0-beta.3/'+good['setup'])
    else:
     expect(launch).to_have_count(0);expect(setup).to_have_count(0)
     expect(page.locator('.dialog-distribution small')).to_contain_text('BlackCodexDialog.exe')
    expect(page.locator('.dialog-distribution small')).to_contain_text('UNSIGNED')
   else:
    expect(page.locator('.dialog-distribution')).to_have_count(0)
    expect(page.locator('a[href="blackcodex-dialog-08://open"]')).to_have_count(0)
  check();page.get_by_role('button',name='Создать аккаунт',exact=True).click();expect(page.get_by_role('heading',name='Регистрация',exact=True)).to_be_visible();check()
  assert not blocked and not errors and not posts
  if embedded:assert not hits
  else:assert hits
  print('DISTRIBUTION_GATE_PASS',label,flush=True);c.close()

def stickers(browser,w,h,theme):
 c,blocked,posts,hits=context(browser,w,h,theme,authed=True);page=c.new_page();errors=[];page.on('pageerror',lambda e:errors.append(type(e).__name__))
 page.goto(ORIGIN);page.get_by_test_id('chat-2').click(timeout=5000)
 expect(page.get_by_test_id('message').locator('img[src="/stickers/newyear2027/love.webp"]')).to_have_count(1)
 expect(page.get_by_test_id('message').locator('svg.line-sticker')).to_have_count(1)
 page.get_by_role('button',name='Стикеры',exact=True).click()
 panel=page.get_by_role('region',name='Стикеры',exact=True)
 expect(panel).to_be_visible();selector=panel.get_by_label('Набор стикеров')
 selector.select_option(label=RAVEN)
 grid=panel.locator('.xp-sets')
 expect(grid.get_by_role('button')).to_have_count(12)
 expect(grid.locator('.xp-sticker-emoji')).to_have_count(0)
 for label in LABELS:
  item=grid.get_by_role('button',name=label,exact=True)
  expect(item).to_have_count(1);item.scroll_into_view_if_needed()
  assert item.get_attribute('title')==label
  expect(item.locator('img.line-sticker')).to_have_count(1)
  item.locator('img').evaluate('(img)=>img.decode()')
  assert item.locator('img').evaluate('(img)=>img.naturalWidth===512 && img.naturalHeight===512')
  # Accessible metadata remains but only the original art is visible in the grid.
  assert item.inner_text().strip()==''
 if args.screens:
  grid.locator('button').first.scroll_into_view_if_needed()
  page.screenshot(path=str(args.screens/f'raven-{theme}-{w}.png'),animations='disabled')
 # Other catalog sets, original previews and emoji search/send unaffected.
 for pack in ('Кот Линия','Робот Бит'):
  selector.select_option(label=pack);expect(grid.get_by_role('button')).to_have_count(6)
  expect(grid.locator('svg.line-sticker')).to_have_count(6);expect(grid.locator('.xp-sticker-emoji')).to_have_count(0)
 selector.select_option(label=RAVEN)
 grid.get_by_role('button',name='👍 Одобряю',exact=True).click()
 expect(panel.locator('.xp-preview strong')).to_have_text('👍 Одобряю')
 expect(panel.locator('.xp-preview img')).to_have_attribute('src','/stickers/newyear2027/up.webp')
 panel.get_by_role('button',name='Отправить стикер').click()
 expect(page.get_by_test_id('message').locator('img[src="/stickers/newyear2027/up.webp"]')).to_have_count(1)
 assert posts==[{'sticker':'line-ravenup'}]
 expect(page.get_by_test_id('message').locator('img[src="/stickers/newyear2027/love.webp"]')).to_have_count(1)
 page.get_by_role('button',name='Стикеры',exact=True).click()
 expect(panel.locator('.xp-sticker-emoji')).to_have_count(0)
 expect(panel.get_by_role('button',name='👍 Одобряю',exact=True)).to_have_count(1)
 panel.get_by_role('button',name='Закрыть панель «Стикеры»',exact=True).click()
 page.get_by_role('button',name='Эмодзи',exact=True).click()
 emojis=page.get_by_role('region',name='Эмодзи',exact=True)
 expect(emojis.get_by_label('Поиск эмодзи')).to_be_visible()
 emojis.get_by_label('Поиск эмодзи').fill('😂')
 expect(emojis.get_by_role('button',name='😂',exact=True)).to_be_visible()
 assert not blocked and not errors
 print('RAVEN_GRID_ART_AND_SEND_PASS',theme,w,'12 Raven; 6+6 original; exact POST; existing messages; recent; emoji search',flush=True)
 c.close()
try:
 with sync_playwright() as pw:
  b=pw.chromium.launch(executable_path=os.environ.get('DIALOG_CHROMIUM','/usr/bin/chromium'),headless=True,chromium_sandbox=True)
  distribution(b);stickers(b,1440,900,'dark');stickers(b,390,844,'light');b.close()
 print('STICKERS_DISTRIBUTION_UI_PASS sandboxed Chromium, synthetic local HTTP; native Windows NOT RUN',flush=True)
finally:server.shutdown();server.server_close()
