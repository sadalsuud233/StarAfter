"""Native Tk view. Launched by the Go controller over private stdin/stdout."""
import json, sys, threading, queue, os, tkinter as tk
from tkinter import ttk, filedialog, simpledialog, messagebox

config=json.loads(sys.stdin.buffer.readline())
root=tk.Tk()
root.withdraw()
root.title(config['name'])
root.geometry('1024x718')
root.minsize(870,650)
lang=config['lang']
bg,ink,muted,accent,night='#f2f5fa','#152b44','#50637a','#007461','#14263f'
font='Microsoft YaHei UI' if sys.platform=='win32' else 'TkDefaultFont'
root.configure(bg=bg)
root.option_add('*Font',(font,10))
fields={}
selected=0
busy=False
refresh_job=None
automatic=tk.BooleanVar(root,value=True)
offline_idx=next((i for i,a in enumerate(config['actions']) if a['ID']=='offline'),None)
pipe=queue.Queue()
def L(zh,en): return zh if lang=='zh' else en
def send(**kw):
    sys.stdout.buffer.write(json.dumps(kw,ensure_ascii=False).encode()+b'\n')
    sys.stdout.buffer.flush()
def read_loop():
    try:
        while True:
            b=sys.stdin.buffer.readline()
            if not b:break
            pipe.put(json.loads(b))
    finally:
        # Close a modal password/card dialog as well if the supervising Go process exits.
        try: root.after(0, root.destroy)
        except RuntimeError: pass

def activity():
    if not busy:return
    runbtn.config(state='disabled')
    bar.start(18)

def finish(text,ok):
    global busy
    busy=False
    bar.stop()
    runbtn.config(state='normal')
    status.config(text=L('已完成','Complete') if ok else L('已停止','Stopped'),fg=accent if ok else '#a93434')
    output.config(state='normal')
    output.delete('1.0','end')
    try:
        v=json.loads(text)
        if isinstance(v,(list,dict)):text=json.dumps(v,ensure_ascii=False,indent=2)
    except ValueError:pass
    output.insert('end',text)
    output.config(state='disabled')

def cancel_refresh():
    global refresh_job
    if refresh_job is not None:
        root.after_cancel(refresh_job)
        refresh_job=None

def schedule_refresh(delay=3000):
    global refresh_job
    cancel_refresh()
    if not config['smoke'] and selected==offline_idx and automatic.get() and not busy:
        refresh_job=root.after(delay,refresh_only)

def refresh_only():
    global refresh_job
    refresh_job=None
    if selected==offline_idx and automatic.get() and not busy:
        execute()

def show_report(report):
    ready=report['ready']
    checks=report['checks']
    blocked=sum(c['status'] in ('blocked','unknown') for c in checks)
    status.config(text=L('已离线','Offline') if ready else L(f'{blocked} 项待处理',f'{blocked} to resolve'),fg=accent if ready else '#a93434')
    labels={'ok':L('通过','PASS'),'info':L('提示','INFO'),'blocked':L('阻止','BLOCKED'),'unknown':L('待核实','UNKNOWN')}
    output.config(state='normal')
    output.delete('1.0','end')
    output.insert('end',report['summary']+'\n','good' if ready else 'bad')
    for c in sorted(checks,key=lambda c:c['status'] in ('ok','info')):
        kind=c['status']
        output.insert('end','  '+labels[kind]+'  ',kind)
        output.insert('end','   '+c['label']+'\n','heading')
        output.insert('end',c['detail']+'\n','advice')
    output.config(state='disabled')
    if selected!=offline_idx and offline_idx is not None:
        inspect_btn.config(text=L('查看实时诊断','Live diagnostics'))
        inspect_btn.pack(side='left',padx=8)
    schedule_refresh()

def card(text):
    dialog=tk.Toplevel(root)
    dialog.title(L('离线恢复卡','Offline recovery card'))
    dialog.configure(bg='white',padx=24,pady=24)
    dialog.transient(root)
    dialog.grab_set()
    tk.Label(dialog,text=text,bg='white',fg=ink,font=('Consolas',13),justify='left').pack(pady=16)
    tk.Label(dialog,text=L('请抄录，或用已连接的本地 USB 打印机打印。','Transcribe or use an attached USB printer.'),fg=muted,bg='white').pack()
    action=[None]
    def done(value):
        action[0]=value
        dialog.destroy()
    ttk.Button(dialog,text=L('打印恢复卡','Print recovery card'),command=lambda:done("PRINT")).pack(side='left',pady=15)
    ttk.Button(dialog,text=L('已单独保管','Stored separately'),command=lambda:done("OK")).pack(side='right')
    root.wait_window(dialog)
    return action[0]

def review(message):
    if len(message)<420 and message.count('\n')<8:
        return messagebox.askyesno(L('请本人确认','Confirm operation'),message,default='no',parent=root)
    dialog=tk.Toplevel(root)
    dialog.transient(root)
    dialog.title(L('请逐项审核','Review before confirming'))
    dialog.geometry('740x565')
    dialog.grab_set()
    panel=ttk.Frame(dialog,padding=18)
    panel.pack(fill='both',expand=True)
    area=tk.Text(panel,wrap='word',padx=12,pady=12,width=50,height=14,bg='white',fg=ink)
    bar=ttk.Scrollbar(panel,command=area.yview)
    area.config(yscrollcommand=bar.set)
    area.insert('1.0',message)
    area.config(state='disabled')
    bar.pack(side='right',fill='y')
    area.pack(fill='both',expand=True)
    approved=[False]
    def approve():
        approved[0]=True
        dialog.destroy()
    cancel=ttk.Button(dialog,text=L('取消','Cancel'),command=dialog.destroy)
    cancel.pack(side='left',padx=20,pady=(0,16))
    cancel.focus()
    ttk.Button(dialog,text=L('我已核对，确认执行','I reviewed this and approve'),command=approve).pack(side='right',padx=20,pady=(0,16))
    dialog.bind('<Escape>',lambda event:dialog.destroy())
    root.wait_window(dialog)
    return approved[0]

def poll():
    try:
        while True:
            event=pipe.get_nowait()
            k=event['kind']
            if k=='locked':
                root.destroy()
                return
            q=event['text']
            if k=='done':
                position=output.yview()[0]
                finish(q,event['ok'])
                if 'isolation' in event:
                    show_report(event['isolation'])
                    if selected==offline_idx:output.yview_moveto(position)
                continue
            value=None
            if k=='confirm':
                if review(q):value='YES'
            elif k=='dir':
                value=filedialog.askdirectory(parent=root,title=q,mustexist=True) or None
            elif k=='card': value=card(q)
            else:
                value=simpledialog.askstring(config['name'],q,show='*' if k=='secret' else '',parent=root)
            send(ok=value is not None,value=value or '')
            del q,value,event
    except queue.Empty: pass
    root.after(140,poll)

def execute():
    global busy
    if busy:return
    cancel_refresh()
    busy=True
    inspect_btn.pack_forget()
    status.config(text=L('核验中…','Checking…'),fg=muted)
    activity()
    send(id=config['actions'][selected]['ID'],values={k:v.get() for k,v in fields.items()},lang=lang)
def browse(k,mode):
    f=filedialog.askdirectory(mustexist=True) if mode=='dir' else filedialog.askopenfilename()
    if f:fields[k].set(f)
def single_defaults(action):
    base=config.get('singleFolder')
    if not base or action not in ('init','drill','reset','authorize','endorse','revoke','devices','offline'):
        return {}
    private=os.path.join(base,'private')
    values=dict(storage='single-usb',mode='temporary',drive=private,dir=os.path.join(base,'public'))
    if config['smoke'] or action in ('init','devices','offline'): return values
    try:
        import re
        names=[n for n in os.listdir(private) if re.fullmatch(r'root-[a-f0-9]{24}\.vault',n)]
        if len(names)==1:
            values['vault']=os.path.join(private,names[0])
            receipt=os.path.join(values['dir'],'verified-'+names[0][5:-6]+'.json')
            if os.path.isfile(receipt):values['receipt']=receipt
    except OSError: pass
    return values

def select(i,previous=None):
    global selected,fields
    if busy:return
    cancel_refresh()
    inspect_btn.pack_forget()
    selected=i
    fields={}
    a=config['actions'][i]
    for n,b in enumerate(items):
        b.config(bg='#25435e' if n==i else night,fg='#9af2d5' if n==i else '#dae5f2')
    title.config(text=L(a['ZH'],a['EN']))
    note.config(text=(L('仅限离线  ·  网络恢复或闲置 5 分钟将自动锁定','Offline only  /  Locks on connection or after 5 minutes idle') if a['Offline'] else L('敏感操作需本人确认','Requires your confirmation') if a['High'] else L('检查与预览','Checks and preview')))
    for w in form.winfo_children():w.destroy()
    defaults=single_defaults(a['ID'])
    for j,k in enumerate(a['Fields'].split()):
        zh,en,mode,*val=config['fields'][k].split('|')
        default=val[0].split(',')[0] if val else ''
        v=fields[k]=tk.StringVar(value=(previous or {}).get(k,defaults.get(k,default)))
        tk.Label(form,text=L(zh,en),bg='white',fg=ink,anchor='w').grid(row=j,column=0,sticky='ew',pady=5,padx=(0,12))
        if mode=='choice':
            w=ttk.Combobox(form,textvariable=v,state='readonly',values=val[0].split(','),width=24)
        else:w=ttk.Entry(form,textvariable=v,width=29)
        w.grid(row=j,column=1,sticky='ew',ipady=3)
        if mode in ('dir','file'):
            ttk.Button(form,text=L('选择','Browse'),width=8,command=lambda k=k,m=mode:browse(k,m)).grid(row=j,column=2,padx=(9,0))
    if config.get('singleFolder') and a['ID'] in ('init','reset','drill'):
        note.config(text=L('离线操作  ·  单盘无冗余  ·  先确认目录和盘符','Offline  /  One copy only  /  Check the drive and folder'))
    runbtn.config(text=L('继续  →','Continue  →') if a['High'] else L('运行检查  →','Run  →'))
    finish(L('请先核对所选项目与文件。密码只在单独弹窗中输入。','Review your selection. Enter credentials only in the dedicated prompt.'),True)
    status.config(text=L('就绪','Ready'),fg=muted)
    if i==offline_idx:
        note.config(text=L('仅检查本机配置  ·  不向外发请求  ·  不自动解锁','Local checks only  /  No network probes  /  No automatic unlock'))
        runbtn.config(text=L('立即复查','Check now'))
        ttk.Checkbutton(form,text=L('每 3 秒自动复查','Recheck every 3 seconds'),variable=automatic,command=lambda:schedule_refresh(100)).grid(row=0,column=2,padx=(13,0))
        schedule_refresh(150)

def switch():
    global lang
    if busy:return
    values={k:v.get() for k,v in fields.items()}
    lang='en' if lang=='zh' else 'zh'
    for i,a in enumerate(config['actions']):items[i].config(text=L(a['ZH'],a['EN']))
    select(selected,values)
left=tk.Frame(root,bg=night,width=254)
left.pack(side='left',fill='y')
left.pack_propagate(False)
tk.Label(left,text='★  StarAfter',bg=night,fg='#ffd381',font=(font,17,'bold')).pack(anchor='w',padx=20,pady=(23,1))
tk.Label(left,text=config['name'].replace('StarAfter ','')+'   /   '+config['version'],bg=night,fg='#b6c8de').pack(anchor='w',padx=22,pady=(0,20))
ttk.Button(left,text='简体中文  /  English',command=switch).pack(side='bottom',fill='x',padx=18,pady=20)
items=[]
for i,a in enumerate(config['actions']):
    b=tk.Label(left,text=L(a['ZH'],a['EN']),bg=night,anchor='w',cursor='hand2',padx=11,pady=7,font=(font,10))
    b.pack(fill='x',padx=10,pady=1)
    b.bind('<Button-1>',lambda event,i=i:select(i))
    items.append(b)
body=tk.Frame(root,bg=bg)
body.pack(fill='both',expand=True,padx=25,pady=22)
title=tk.Label(body,font=(font,18,'bold'),bg=bg,fg=ink)
title.pack(anchor='w')
note=tk.Label(body,bg=bg,fg=muted)
note.pack(anchor='w',pady=(4,17))
form=tk.Frame(body,bg='white',padx=19,pady=14)
form.pack(fill='x')
form.columnconfigure(1,weight=1)
strip=tk.Frame(body,bg=bg)
strip.pack(fill='x',pady=14)
runbtn=tk.Button(strip,bg=accent,activebackground='#055548',activeforeground='white',fg='white',relief='flat',padx=23,pady=7,command=execute,font=(font,10,'bold'))
runbtn.pack(side='right')
status=tk.Label(strip,bg=bg,fg=muted)
status.pack(side='left')
bar=ttk.Progressbar(strip,mode='indeterminate',length=115)
bar.pack(side='left',padx=14)
inspect_btn=ttk.Button(strip,command=lambda:select(offline_idx))
pane=tk.Frame(body,bg='white')
pane.pack(fill='both',expand=True)
scroll=ttk.Scrollbar(pane)
scroll.pack(side='right',fill='y')
output=tk.Text(pane,wrap='word',relief='flat',padx=18,pady=12,fg=ink,bg='white',spacing3=4,width=32,height=7,yscrollcommand=scroll.set)
output.pack(fill='both',expand=True)
scroll.config(command=output.yview)
for tag,fg,fill in [('ok','#09634d','#daf5e9'),('info','#265683','#e6f1fc'),('blocked','#932d2d','#fde8e7'),('unknown','#78420a','#fff0d3')]:
    output.tag_configure(tag,foreground=fg,background=fill,font=(font,9,'bold'),spacing1=6)
for tag,fg in [('heading',ink),('good',accent),('bad','#a93434')]:
    output.tag_configure(tag,foreground=fg,font=(font,10,'bold'),spacing1=5)
output.tag_configure('advice',foreground=muted,spacing3=8)
select(offline_idx if config.get('singleFolder') and offline_idx is not None else 0)
if config['smoke']:
    for i in range(len(items)):
        select(i)
        switch()
        switch()
        if i==offline_idx:
            for ready in (False,True):
                kinds=['ok','info'] if ready else ['ok','info','blocked','unknown']
                show_report(dict(ready=ready,summary='Test',checks=[dict(label='Adapter',detail='Test',status=k) for k in kinds]))
                assert all(output.tag_ranges(k) for k in kinds)
        root.update_idletasks()
    root.destroy()
else:
    root.deiconify()
    threading.Thread(target=read_loop,daemon=True).start()
    root.after(125,poll)
    if selected==0 and config['actions'][0]['ID']=='health':
        root.after(175,lambda:execute() if selected==0 else None)
    root.mainloop()
