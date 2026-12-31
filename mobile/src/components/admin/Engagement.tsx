import { useState } from "react";
import { Text, View } from "react-native";
import { Button } from "@/components/ui";
import { api } from "@/lib/api";
import type { Member, Reward } from "@/lib/types";
import { Data, Input, Save, styles as s } from "./shared";

type Review = {id:string; dish:string; rating:number; comment:string; replies:{author:string; message:string}[]};
export function Reviews({owner}: {owner:boolean}) {
  const [offset,setOffset] = useState(0);
  return <Data<{reviews:Review[]; total:number}> path={"/reviews?offset="+offset}>{({reviews,total},reload) => <>
    <Text style={s.note}>{total} public reviews. Replies are public. Keep names and order details private.</Text>
    {reviews.map(r => <Feedback key={r.id} review={r} owner={owner} done={reload} />)}
    {offset > 0 && <Button label="First page" variant="ghost" onPress={() => setOffset(0)} />}
    {!!reviews.length && offset + reviews.length < total && <Button label="Next page" onPress={() => setOffset(offset+reviews.length)} />}
  </>}</Data>;
}

function Feedback({review:r,owner,done}: {review:Review; owner:boolean; done:()=>void}) {
  const [message,setMessage] = useState("");
  const path = "/admin/reviews/"+r.id;
  return <View style={s.card}>
    <Text style={s.title}>{r.dish} · {r.rating}/5</Text>
    <Text>{r.comment}</Text>
    {r.replies?.map((reply,i) => <Text key={i}>{reply.author} · {reply.message}</Text>)}
    <Input label="Public reply" multiline value={message} onChangeText={setMessage} />
    <Save label="Publish reply" detail={message} disabled={!message.trim()} done={done}
      run={() => api(path+"/reply",{body:{message}})} />
    {owner && <Save label="Hide review" detail="Remove this review and its replies from public view." done={done}
      run={() => api(path+"/hide",{body:{}})} />}
  </View>;
}

export function Loyalty() {
  const [query,setQuery] = useState("");
  const [id,setId] = useState("");
  const [name,setName] = useState("");
  const [cost,setCost] = useState("");
  return <>
    <Input label="Member loyalty ID" autoCapitalize="characters" value={query} onChangeText={v => {setQuery(v); setId("");}} />
    <Button label="Find member" disabled={!query.trim()} onPress={() => setId(query.trim().toUpperCase())} />
    {id && <Data<Member> path={"/admin/loyalty/"+encodeURIComponent(id)}>{(member,reload) =>
      <Adjustment member={member} done={reload} />}</Data>}
    <Data<{rewards:Reward[]}> path="/admin/rewards">{({rewards},reload) => <>
      <View style={s.card}>
        <Input label="New reward" value={name} onChangeText={setName} />
        <Input label="Points required" keyboardType="number-pad" value={cost} onChangeText={setCost} />
        <Save label="Create reward" detail={name+" · "+cost+" points"} disabled={!name.trim() || !(Number(cost)>0)}
          run={() => api("/admin/rewards",{body:{name,points_cost:Number(cost),description:"",active:true}})}
          done={() => {setCost("");setName("");reload();}} />
      </View>
      {rewards.map(({id,name,description,points_cost,active,photo_key}) => <View style={s.card} key={id}>
        <Text style={s.title}>{name} · {points_cost} points</Text>
        <Save label={active ? "Hide reward" : "Show reward"} detail={name} done={reload}
          run={() => api("/admin/rewards/"+id,{method:"PUT",body:{name,description,points_cost,photo_key,active:!active}})} />
      </View>)}
    </>}</Data>
  </>;
}

function Adjustment({member,done}: {member:Member; done:()=>void}) {
  const [points,setPoints] = useState("");
  const [note,setNote] = useState("");
  return <View style={s.card}>
    <Text style={s.title}>{member.name} · {member.balance} points</Text>
    <Input label="Points to add or deduct (use − for deductions)" value={points} onChangeText={setPoints} />
    <Input label="Reason" value={note} onChangeText={setNote} />
    <Save label="Adjust balance" detail={member.loyalty_id+" · "+points+" points"} disabled={!/^-?\d+$/.test(points) || !Number(points) || !note.trim()}
      done={done} run={() => api("/admin/loyalty/"+member.user_id+"/adjust",{body:{delta:Number(points),note}})} />
  </View>;
}

type Post = {id:string; channel:string; revision:number; state:string; copy:string; brief:string; image:string; events:{name:string;comment:string;action:string}[]};
export function Marketing() {
  return <Data<{posts:Post[]}> path="/admin/marketing">{({posts},reload) => <>
    {!posts.length && <Text>No campaigns yet.</Text>}
    {posts.map(post => <Campaign key={post.id} post={post} done={reload} />)}
  </>}</Data>;
}

function Campaign({post,done}: {post:Post; done:()=>void}) {
  const [comment,setComment] = useState("");
  return <View style={s.card}>
    <Text style={s.title}>{post.channel} · {post.state}</Text>
    <Text selectable>{post.copy || post.brief}</Text>
    {!!post.image && <Text>Review the attached image on the owner site before approval.</Text>}
    {post.events?.filter(e => e.comment).slice(0,5).map((e,i) => <Text key={i}>{e.name} · {e.comment}</Text>)}
    {post.state === "review" && <>
      <Input label="Review comment" multiline value={comment} onChangeText={setComment} />
      <Save label="Request changes" disabled={!comment.trim()} detail={comment} done={done}
        run={() => api("/admin/marketing",{body:{id:post.id,revision:post.revision,action:"changes",comment}})} />
    </>}
  </View>;
}
