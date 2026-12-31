// Copied only into the disposable emulator build. No network fallthrough.
let login = -1;
const roles = ["owner", "chef", "driver", "customer"];
const date = "2026-12-31";
const dish = {id:"dal", name:"Yellow dal", price_cents:850, active:true, description:"Lentils", kind:"item"};
const order = {id:"sample",order_id:"abcd1234",status:"placed",area:"Brunswick",customer_name:"Alex",
  payment_method:"cod",lines:[{id:"line",name:dish.name,qty:2}],history:[]};
let published = true;
let paused = false;

export async function openAuthSessionAsync(_, callback) {
  return {type:"success",url:callback+"?code=test&state=fixture"};
}

export async function fixtureFetch(url, init) {
  const path = url.split("/api/v1/")[1].split("?")[0];
  const request = JSON.parse(init.body || "{}");
  const response = (data, status=200) => new Response(JSON.stringify(data), {status,headers:{"Content-Type":"application/json"}});
  if (path === "auth/mobile/start") return response({url:"https://login.fe3dr.com/oauth2/authorize?test",state:"fixture",verifier:"fixture"});
  if (path === "auth/mobile/exchange") return response({token:roles[++login]});
  const role = init.headers["X-MD-Mobile"];
  const owner = role === "owner";
  const chef = role === "chef";
  const driver = role === "driver";
  const menu = {days:[{date,open:true,items:published ? [dish] : []}]};
  if (path === "config") return response({today:date});
  if (path === "menu") return response(menu);
  if (!role) return response({error:"No session"},401);
  if (path === "me") return response({user:{id:role,email:role+"@example.test",name:"Tester",is_admin:owner,is_chef:chef,is_driver:driver}});
  if (path === "admin/queue" && (chef || owner)) return response({cards:url.endsWith(date) ? [order] : []});
  if (path === "admin/deliveries" && (driver || owner)) return response({stops:[{...order,status:"ready"}]});
  if (path === "admin/queue/sample/status" && request.status === "accepted" && (owner || chef)) {
    order.status = "accepted";
    return response({});
  }
  if (path === "admin/recipes" && (chef || owner)) return response({recipes:[{item_id:"dal",name:"Dal recipe",servings:2,steps:"Simmer",ingredients:"Dal",notes:""}]});
  if (!owner) return response({error:"Not allowed"},403);
  if (path === "admin/menu/"+date && init.method === "PUT") {
    published = request.item_ids.includes("dal");
    return response({});
  }
  if (path === "admin/settings" && init.method === "PUT") {
    paused = request.pause_orders;
    return response({});
  }
  const responses = {
    "admin/analytics":{orders:5,customers:3,new_customers:1,revenue_cents:4250,top_items:[]},
    "admin/customers":{customers:[{id:"alex",name:"Alex",email_masked:"a…",phone_masked:"…123",orders:2,spent_cents:1700,cancelled:0,owed_cents:0}]},
    "admin/chat/threads":{threads:[{thread_id:"thread",name:"Alex",preview:"Need help",unread:1,state:"waiting"}]},
    "admin/menu":menu,
    "admin/items":{items:[dish]},
    "admin/availability":{days:[{date,booked:3,closed:false,note:""}]},
    "admin/portions":{profiles:[{profile:"rice_serving",dishes:["Basmati"],piece_unit:"pieces",measure:"g",sizes:[{size:"regular",pieces:1,amount:200}]}]},
    "admin/finance":{from:date,to:date,sales_cents:4250,delivery_fee_cents:0,fees_owed_cents:0,cash_to_collect_cents:850,payid_to_collect_cents:0,points_liability_cents:0},
    "admin/inventory":{sales:4250,costs:500,profit:3750,stock:[]},
    reviews:{total:1,reviews:[{id:"review",dish:"Dal",comment:"Lovely food",rating:5}]},
    "admin/rewards":{rewards:[{id:"reward",name:"Free bread",points_cost:50,active:true}]},
    "admin/marketing":{posts:[{id:"post",channel:"WhatsApp",state:"review",copy:"Summer specials"}]},
    "admin/team":{members:[{email:"chef@example.test",chef:true}]},
    "admin/settings":{timezone:"Australia/Melbourne",pause_orders:paused,max_meals_per_day:20},
  };
  return path in responses ? response(responses[path]) : response({error:"Unexpected fixture route "+path},400);
}
