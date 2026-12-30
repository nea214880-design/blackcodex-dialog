#!/usr/bin/env python3
"""Real Chromium rendering + explicit synthetic HTTP mocks for auth UI only."""
from pathlib import Path
import collections, json, os, sys, threading
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from playwright.sync_api import sync_playwright, expect
ROOT=Path(__file__).resolve().parents[1]
DIST=ROOT/'frontend/dist'
OUT=Path(os.environ.get('DIALOG_AUTH_UI_EVIDENCE','/tmp/dialog-auth-ui-evidence'))
OUT.mkdir(parents=True,exist_ok=True)
TOKEN='a'*64  # synthetic value only, never a real credential
TOKEN_B='b'*64
PW='Fake-QA-Password-01!'
assert (DIST/'index.html').is_file(), 'build frontend first'
class Quiet(SimpleHTTPRequestHandler):
 def log_message(self,*a): pass
srv=ThreadingHTTPServer(('127.0.0.1',0),lambda *a,**kw:Quiet(*a,directory=str(DIST),**kw))
threading.Thread(target=srv.serve_forever,daemon=True).start()
ORIGIN=f'http://127.0.0.1:{srv.server_port}'
counts=collections.Counter()
def check(v,key):
 assert v,key
 counts[key]+=1
def heading(page,title):
 expect(page.get_by_role('heading',name=title,exact=True)).to_be_visible(timeout=5000)
def click(page,label):
 page.get_by_role('button',name=label,exact=True).click(timeout=5000)
def fill(page,selector,val):
 page.locator(selector).fill(val,timeout=5000)
def goto(page,fragment=''):
 page.goto(ORIGIN+'/'+fragment,wait_until='domcontentloaded')
def css(page):
 page.evaluate('document.fonts.ready')
 return page.evaluate("""() => ({font: getComputedStyle(document.body).fontFamily, actual:document.fonts.check('16px Onest','Тест ABC'), screen:document.documentElement.clientWidth, page:document.documentElement.scrollWidth, frame:document.querySelector('.auth-gate').scrollWidth, frameClient:document.querySelector('.auth-gate').clientWidth, content:document.querySelector('.line-auth-main').getBoundingClientRect().width})""")
class Fixture:
 def __init__(self,context):
  self.c=context; self.posts=[]; self.custom={}; self.holds={}; self.blocked=[]
  def route(r):
   req=r.request; u=req.url
   if not u.startswith(ORIGIN+'/'):
    self.blocked.append(u.split('://')[0]);return r.abort()
   if not u.startswith(ORIGIN+'/api/'):return r.continue_()
   path=u.removeprefix(ORIGIN+'/api/')
   if req.method=='POST':
    body=req.post_data_json
    self.posts.append((path,body))
    if path in self.holds:
     self.holds[path].append(r);return
    status=self.custom.get(path,401 if path=='login' else (202 if path in ('register','auth/forgot','auth/resend') else 200))
    return r.fulfill(status=status,json={'ok':True} if status<300 else {'error':'SYNTHETIC_RAW_BACKEND_MESSAGE'})
   if path=='me':return r.fulfill(status=401,json={})
   return r.fulfill(status=200,json=[])
  context.route('**/*',route)
 def latest(self,path,keys):
  a,b=self.posts[-1]
  check(a==path and set(b)==set(keys),'exact_post_contract')
  return b
def snap(page,contextlabel,state,screen=True):
 m=css(page);check(m['actual'] and 'Onest' in m['font'],'local_onest')
 check(m['page']<=m['screen']+1 and m['frame']<=m['frameClient']+1,'no_horizontal_overflow')
 check(m['content']>0,'layout')
 if screen:page.screenshot(path=str(OUT/f'{contextlabel}-{state}.png'),animations='disabled')
 # Very short viewports scroll vertically; confirm that even the bottom legal
 # controls are reachable instead of being clipped by the card.
 bottom=page.locator('.auth-legal a').last;bottom.scroll_into_view_if_needed()
 expect(bottom).to_be_in_viewport()
 page.locator('.auth-gate').evaluate('(el)=>el.scrollTop=0')
 counts['footer_reachable']+=1
 return m
def no_leak(page,fixture):
 check(TOKEN not in page.url and TOKEN_B not in page.url and 'dialog-auth' not in page.url,'fragment_scrubbed')
 state=page.evaluate("JSON.stringify({local:Object.fromEntries(Object.entries(localStorage)),session:Object.fromEntries(Object.entries(sessionStorage)),state:history.state})")
 check(TOKEN not in state and TOKEN_B not in state and PW not in state,'not_persisted')
 check(not fixture.blocked,'no_third_party_network')
def transitions(page,fx,label,screen=True):
 goto(page); heading(page,'Вход');snap(page,label,'login',screen)
 style=page.evaluate("""() => {let f=document.querySelector('.auth-forgot-link'),l=document.querySelector('.auth-fields>label'),foot=document.querySelector('.auth-legal');return {forgot:getComputedStyle(f).backgroundColor,footer:getComputedStyle(foot).backgroundColor,label:getComputedStyle(l).flexDirection}}""")
 check(style=={'forgot':'rgba(0, 0, 0, 0)','footer':'rgba(0, 0, 0, 0)','label':'column'},'visual_scope_cascade')

 check(page.get_by_text('Приложение пока недоступно для скачивания',exact=True).count()==0,'no_unsigned_advertising')
 for u in ['/privacy.html','/terms.html']:
  check(page.locator(f'a[href="{u}"]').count()==1,'legal_link_present')
 fill(page,'input[name=email]','qa@example.invalid');fill(page,'input[name=password]',PW)
 click(page,'Показать пароль');check(page.locator('input[name=password]').get_attribute('type')=='text','password_visibility')
 click(page,'Скрыть пароль');check(page.locator('input[name=password]').get_attribute('type')=='password','password_visibility')
 # Never trust a raw API error payload.
 click(page,'Войти');expect(page.get_by_role('alert')).to_contain_text('Не удалось войти');check('SYNTHETIC_RAW_BACKEND_MESSAGE' not in page.locator('body').inner_text(),'error_sanitized')
 snap(page,label,'login-error',screen);fx.latest('login',['email','password'])
 click(page,'Создать аккаунт');heading(page,'Регистрация');snap(page,label,'register',screen)
 check(page.evaluate("document.activeElement.id")== 'dialog-auth-title','heading_focus')
 fill(page,'input[name=name]','Тест');fill(page,'input[name=username]','testuser');fill(page,'input[name=email]','qa@example.invalid');fill(page,'input[name=password]',PW);fill(page,'input[name=repeat]','Other-Password-01!')
 n=len(fx.posts);click(page,'Создать аккаунт');expect(page.get_by_role('alert')).to_contain_text('не совпадают');check(len(fx.posts)==n,'mismatch_local')
 fill(page,'input[name=repeat]',PW)
 fx.custom['register']=403;click(page,'Создать аккаунт');expect(page.get_by_role('alert')).to_contain_text('Регистрация сейчас закрыта');snap(page,label,'register-closed',screen)
 fx.custom['register']=202;fill(page,'input[name=password]',PW);fill(page,'input[name=repeat]',PW)
 click(page,'Создать аккаунт');heading(page,'Проверьте почту');snap(page,label,'register-sent',screen)
 fx.latest('register',['name','username','email','password']);check(page.locator('input[name=password]').count()==0,'register_not_login')
 click(page,'Запросить новое письмо');heading(page,'Письмо подтверждения');snap(page,label,'resend',screen)
 fill(page,'input[name=email]','qa@example.invalid');click(page,'Отправить письмо');heading(page,'Проверьте почту');snap(page,label,'resend-sent',screen);fx.latest('auth/resend',['email'])
 click(page,'Вернуться ко входу');click(page,'Забыли пароль?');heading(page,'Восстановление пароля');snap(page,label,'forgot',screen)
 fill(page,'input[name=email]','qa@example.invalid');fx.custom['auth/forgot']=429;click(page,'Восстановить пароль');expect(page.get_by_role('alert')).to_contain_text('Слишком много попыток');snap(page,label,'forgot-rate',screen)
 fx.holds['auth/forgot']=[]
 click(page,'Восстановить пароль');expect(page.get_by_role('button',name='Пожалуйста, подождите…')).to_be_disabled();expect(page.get_by_role('status')).to_contain_text('Выполняем запрос')
 check(len(fx.holds['auth/forgot'])==1,'one_pending_request')
 r=fx.holds.pop('auth/forgot')[0];r.fulfill(status=202,json={'ok':True})
 heading(page,'Проверьте почту');snap(page,label,'forgot-sent',screen);fx.latest('auth/forgot',['email'])
 n=len(fx.posts);goto(page,'#dialog-auth=verify&token='+TOKEN);heading(page,'Подтверждение почты');snap(page,label,'verify',screen);no_leak(page,fx);check(len(fx.posts)==n,'verify_explicit')
 fill(page,'input[name=password]',PW);fx.custom['auth/verify']=400;click(page,'Подтвердить почту');expect(page.get_by_role('alert')).to_contain_text('срок действия ссылки');snap(page,label,'verify-error',screen)
 fill(page,'input[name=password]',PW);fx.custom['auth/verify']=200;click(page,'Подтвердить почту');heading(page,'Почта подтверждена');snap(page,label,'verified',screen)
 body=fx.latest('auth/verify',['token','password']);check(body=={'token':TOKEN,'password':PW},'verify_password')
 no_leak(page,fx);click(page,'Вернуться ко входу');heading(page,'Вход')
 n=len(fx.posts)
 # Same document hashchange is accepted exactly once and then erased.
 page.evaluate("(t)=>location.hash='dialog-auth=reset&token='+t",TOKEN_B)
 heading(page,'Новый пароль');snap(page,label,'reset',screen);no_leak(page,fx);check(len(fx.posts)==n,'reset_explicit')
 fill(page,'input[name=password]',PW);fill(page,'input[name=repeat]',PW);click(page,'Показать повтор пароля');check(page.locator('input[name=repeat]').get_attribute('type')=='text','repeat_visibility');click(page,'Скрыть повтор пароля')
 fx.custom['auth/reset']=400;click(page,'Сохранить пароль');expect(page.get_by_role('alert')).to_contain_text('Ссылка недействительна или истекла');snap(page,label,'reset-expired',screen)
 fill(page,'input[name=password]',PW);fill(page,'input[name=repeat]',PW);fx.custom['auth/reset']=200;click(page,'Сохранить пароль');heading(page,'Пароль изменён');snap(page,label,'reset-done',screen)
 body=fx.latest('auth/reset',['token','password']);check(body=={'token':TOKEN_B,'password':PW},'reset_password')
 no_leak(page,fx);click(page,'Вернуться ко входу');heading(page,'Вход')
 n=len(fx.posts);goto(page,'#dialog-auth=reset&token='+TOKEN+'&token='+TOKEN_B)
 heading(page,'Ссылка недействительна');snap(page,label,'invalid',screen);no_leak(page,fx);check(len(fx.posts)==n,'invalid_not_posted')
 # Refresh scrubbed URL must not replay/restore the action.
 page.reload();heading(page,'Вход');check(len(fx.posts)==n,'no_replay_after_reload')
def main():
 with sync_playwright() as pw:
  browser=pw.chromium.launch(executable_path=os.environ.get('DIALOG_CHROMIUM','/usr/bin/chromium'),headless=True,chromium_sandbox=True)
  cases=[('desktop-light',1440,900,'light',False,True),('desktop-dark',1440,900,'dark',False,True),('mobile-light',390,844,'light',False,True),('mobile-dark',390,844,'dark',False,True),('narrow-320',320,568,'light',False,False),('wide-1920',1920,1080,'dark',False,False),('desktop-embedded-760',760,520,'dark',True,False)]
  for label,w,h,theme,embedded,save in cases:
   context=browser.new_context(viewport={'width':w,'height':h},color_scheme=theme)
   if embedded:context.add_init_script('window.dialogDesktop={};')
   fx=Fixture(context);page=context.new_page()
   errors=[];page.on('pageerror',lambda e: errors.append(type(e).__name__))
   transitions(page,fx,label,save)
   check(not errors,'no_page_errors')
   if embedded:check(page.locator('.dialog-distribution').count()==0,'embedded_no_external_install')
   print('CASE_PASS',label,len(fx.posts),flush=True)
   context.close()
  browser.close()
 print('ASSERTIONS',sum(counts.values()),json.dumps(counts,sort_keys=True),flush=True)
 print('AUTH_UI_MOCK_PASS; real Chromium, synthetic HTTP, native Windows NOT RUN',flush=True)
if __name__=='__main__':
 try:main()
 finally:srv.shutdown()
