import { useLayoutEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { createPortal } from 'react-dom'
import './context-frame.css'

// Keep the detail in the workspace column so the assistant stays interactive.
export function ContextFrame({children,className='',label}:{children:ReactNode;className?:string;label:string}) {
 const [bounds,setBounds]=useState<{left:number;top:number;width:number;height:number}>()
 useLayoutEffect(()=>{
  const target=document.getElementById('main-content');if(!target)return
  let frame=0
  const measure=()=>{const b=target.getBoundingClientRect();setBounds(v=>v&&v.left===b.left&&v.top===b.top&&v.width===b.width&&v.height===b.height?v:{left:b.left,top:b.top,width:b.width,height:b.height})}
  const observer=new ResizeObserver(measure);observer.observe(target)
  const loop=()=>{measure();frame=requestAnimationFrame(loop)};loop()
  return()=>{observer.disconnect();cancelAnimationFrame(frame)}
 },[])
 return createPortal(<section role="region" aria-label={label} className={`context-frame ${className}`} style={{...bounds,visibility:bounds&&bounds.width>0&&bounds.height>0?'visible':'hidden'}}>{children}</section>,document.body)
}
