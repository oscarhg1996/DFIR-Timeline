"use strict";
const {test} = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const source = fs.readFileSync(path.join(__dirname, "../../internal/server/web/hunt-workflow.js"), "utf8");
const parentSource = fs.readFileSync(path.join(__dirname, "../../internal/server/web/hunts.js"), "utf8");
class Node {
    constructor(tag = "div") {
        this.tagName = tag.toUpperCase();
        this.children = [];
        this.listeners = {};
        this.attributes = {};
        this.parentElement = null;
        this.value = "";
        this.textContent = "";
        this.dataset = {};
        this.hidden = false;
        this.open = false;
        this.disabled = false;
        this.classList = {toggle(){}};
    }

    detach(node) {
        if (node.parentElement) {
            const siblings = node.parentElement.children;
            const index = siblings.indexOf(node);
            if (index >= 0) siblings.splice(index, 1);
        }
        node.parentElement = null;
    }

    append(...nodes) {
        for (const node of nodes) {
            this.detach(node);
            node.parentElement = this;
            this.children.push(node);
        }
    }

    prepend(...nodes) {
        for (const node of nodes) {
            this.detach(node);
            node.parentElement = this;
        }
        this.children.unshift(...nodes);
    }

    replaceChildren(...nodes) {
        for (const child of this.children) {
            child.parentElement = null;
        }
        this.children = [];
        this.append(...nodes);
    }

    setAttribute(name, value) {
        this.attributes[name] = String(value);
    }

    getAttribute(name) {
        return this.attributes[name] ?? null;
    }

    contains(node) {
        return node === this ||
            this.children.some(child => child.contains(node));
    }

    matches(selector) {
        if (selector === ":disabled") {
            return this.disabled ||
                Boolean(this.parentElement?.closest("fieldset")?.disabled);
        }
        return this.tagName.toLowerCase() === selector.toLowerCase();
    }

    closest(selector) {
        for (let node = this; node; node = node.parentElement) {
            if (node.matches(selector)) return node;
        }
        return null;
    }

    addEventListener(name, fn) {
        (this.listeners[name] ||= []).push(fn);
    }

    async dispatchEvent(event) {
        event.target ||= this;
        event.currentTarget = this;

        for (const fn of this.listeners[event.type] || []) {
            await fn(event);
        }

        if (event.bubbles && this.parentElement) {
            await this.parentElement.dispatchEvent(event);
        }
    }

    focus() {}
    reset() {}
    scrollIntoView() {}
    querySelectorAll() { return []; }
    get options() { return this.children; }
}

function walk(node) { return [node, ...node.children.flatMap(walk)]; }
function harness({parent = false, capability = "a".repeat(32), opener = null} = {}) {
    const elements = new Map(); const channels = []; const windowEvents = {};
    const get = id => {
        if (!elements.has(id)) elements.set(id, new Node());
        return elements.get(id);
    };
    class Channel {
        constructor(name) { this.name = name; this.sent = []; channels.push(this); }
        addEventListener(_, fn) { this.receive = data => fn({data}); }
        postMessage(data) { this.sent.push(data); }
        close() { this.closed = true; }
    }
    const window = {opener, matchMedia: () => ({matches:false}), crypto: {getRandomValues: a => a.fill(1)},
        open(){}, close(){this.closed = true;}, confirm: () => true, alert(){},
        addEventListener(name, fn) { windowEvents[name] = fn; }};
    const document = {getElementById: get, createElement: tag => new Node(tag),
        currentScript: {dataset:{}}, visibilityState: "visible", addEventListener(){}};
    const context = vm.createContext({window, document, BroadcastChannel: Channel, location: {hash:"#"+capability, pathname:"/hunt-quick-input"}, history:{replaceState(){}},
        setInterval: () => 1, clearInterval(){}, Event: class {constructor(type, options = {}){this.type=type;Object.assign(this, options);}}, console});
    vm.runInContext(parent ? parentSource : source, context);
    return {window, elements, channels, windowEvents, get, context};
}
function child() {
    const h = harness(); const channel = h.channels[0];
    channel.receive({type:"ready", title:"Test hunt", suggestions:[]});
    const host = h.get("hunt-quick-form-host");
    const field = name => walk(host).find(n => n.name === name);
    const submit = () => host.children[0].dispatchEvent({type:"submit",preventDefault(){}});
    field("title").value = "Network review"; field("category").value = "Network";
    return {...h, channel, host, field, submit};
}
test("invalid capability and opener relationship create no channel", () => {
    assert.equal(harness({capability:"bad"}).channels.length,0);
    assert.equal(harness({opener:{}}).channels.length,0);
});
test("typed count, UTC timestamps and zero/blank distinction", async () => {
    const h = child();
    h.field("input_timezone").value = "UTC";
    await h.field("input_timezone").dispatchEvent({type:"change"});
    h.field("executed_at").value = "2026-12-28T21:00";
    h.field("result_count").value = "15000";
    await h.submit();
    const msg = h.channel.sent.at(-1);
    assert.equal(msg.activity.result_count,15000);
    assert.equal(msg.activity.executed_at,"2026-12-28T21:00:00.000Z");
    assert.equal(msg.activity.search_start,null);
    assert.equal(msg.activity.input_timezone,undefined);
    await h.channel.receive({type:"saved",sequence:1});
    assert.equal(h.field("title").value,"");
    assert.equal(h.field("input_timezone").value,"UTC");
    h.field("title").value="Next"; h.field("category").value="Network";
    h.field("result_count").value="0"; await h.submit();
    assert.equal(h.channel.sent.at(-1).activity.result_count,0);
    await h.channel.receive({type:"saved",sequence:2});
    h.field("title").value="Third"; h.field("category").value="Network";
    await h.submit(); assert.equal(h.channel.sent.at(-1).activity.result_count,null);
});
test("invalid numeric input never submits",async () => {
    const h=child();
    for (const value of ["-1","1.5","abc","9007199254740992"]) {
        h.field("result_count").value=value; await h.submit();
        assert.equal(h.channel.sent.filter(m=>m.type==="add").length,0);
    }
});
test("rejected save retains draft, pending and uncertain saves cannot repeat",async () => {
    const h=child(); await h.submit(); await h.submit();
    assert.equal(h.channel.sent.filter(m=>m.type==="add").length,1);
    await h.channel.receive({type:"saved",sequence:99});
    assert.equal(h.field("title").value,"Network review");
    await h.channel.receive({type:"rejected",sequence:1});
    assert.equal(h.field("title").value,"Network review");
    await h.submit(); await h.channel.receive({type:"uncertain",sequence:2});
    await h.submit(); assert.equal(h.channel.sent.filter(m=>m.type==="add").length,2);
});
test("session closure removes activity fields and hunt title",async () => {
    const h=child(); await h.channel.receive({type:"close"});
    assert.equal(h.host.children.length,0); assert.equal(h.get("hunt-quick-title").textContent,"");
    assert.equal(h.channel.closed,true); assert.equal(h.window.closed,true);
});
const ID="01234567-1234-4123-8123-123456789abc";
const record={schema_version:1,hunt_id:ID,revision:1,metadata:{title:"Test",case_number:"",investigator:"Analyst",status:"open"},intelligence:{},activities:[],assessment:{}};
function activity() {return {title:"Activity",category:"Network",platform:"",description:"",query_language:"",query:"",findings:"",limitations:"",search_start:null,search_end:null,executed_at:null,status:"pending",disposition:"not_assessed",result_count:0};}
async function parentHarness(status=201) {
    const h=harness({parent:true}); let calls=[]; let next=structuredClone(record); let unauthorized=false;
    const controller={render(){},reset(){},setPending(){},hasUnresolvedEdits:()=>false};
    h.window.createHuntIntelligence=()=>controller;
    h.window.createHuntWorkflow=()=>({...controller,filterActivities(){}});
    const workspace=h.window.createHuntWorkspace(async (p,m,data)=>{
        calls.push({p,m,data});
        if(p==="/api/hunts") return {status:200,json:async()=>[{hunt_id:ID,title:"Test",case_number:"",revision:1,status:"open"}]};
        if(m==="POST") {next={...next,revision:next.revision+1,activities:[...next.activities,data.activity]}; return {status,json:async()=>next};}
        return {status:200,json:async()=>next};
    },()=>{unauthorized=true;workspace.reset();});
    await workspace.show();
    const open=walk(h.get("hunt-list")).find(n=>n.textContent==="Open Hunt");
    await open.dispatchEvent({type:"click"});
    await new Promise(setImmediate);
    const button=walk(h.get("hunt-detail")).find(n=>n.textContent==="Input Window");
    await button.dispatchEvent({type:"click"});
    const channel=h.channels[0]; await channel.receive({type:"hello"});
    return {...h,workspace,channel,calls,unauthorized:()=>unauthorized};
}
test("parent binds saves to active hunt and advances revision",async()=>{
    const h=await parentHarness();
    await h.channel.receive({type:"add",sequence:1,activity:activity(),hunt_id:"other"});
    assert.equal(h.calls.at(-1).p,"/api/hunts/"+ID+"/activities");
    assert.equal(h.calls.at(-1).data.revision,1);
    assert.equal(h.channel.sent.at(-1).type,"saved");
    await h.channel.receive({type:"add",sequence:1,activity:activity()});
    assert.equal(h.calls.filter(x=>x.m==="POST").length,1);
    await h.channel.receive({type:"add",sequence:2,activity:activity()});
    assert.equal(h.calls.at(-1).data.revision,2);
    h.workspace.reset();
    assert.equal(h.channel.closed,true);
    await h.channel.receive({type:"add",sequence:3,activity:activity()});
    assert.equal(h.calls.filter(x=>x.m==="POST").length,2);
});
test("parent conflict blocks retry, invalid payload never reaches API",async()=>{
    const h=await parentHarness(409);
    await h.channel.receive({type:"add",sequence:1,activity:{...activity(),result_count:-1}});
    assert.equal(h.calls.filter(x=>x.m==="POST").length,0);
    await h.channel.receive({type:"add",sequence:2,activity:activity()});
    assert.equal(h.channel.sent.at(-1).type,"uncertain");
    await h.channel.receive({type:"add",sequence:3,activity:activity()});
    assert.equal(h.calls.filter(x=>x.m==="POST").length,1);
});
test("parent closes window on unauthorized save",async()=>{
    const h=await parentHarness(401);
    await h.channel.receive({type:"add",sequence:1,activity:activity()});
    assert.equal(h.unauthorized(),true);
    assert.equal(h.channel.closed,true);
});
test("child clears sensitive input on pagehide",async()=>{
    const h=child(); h.windowEvents.pagehide();
    assert.equal(h.host.children.length,0);
    assert.equal(h.channel.closed,true);
    assert.equal(h.get("hunt-quick-title").textContent,"");
});


test("quick input renders inline suggestions without native datalist", async () => {
    const h = child();

    for (const name of ["category", "platform", "query_language"]) {
        const input = h.field(name);
        const wrapper = input.parentElement;
        const menu = wrapper.children.find(
            n => n.className === "hunt-inline-suggestions"
        );

        assert.ok(menu, name + " has inline suggestions");
        assert.equal(input.getAttribute("list"), null);
        assert.equal(menu.hidden, true);

        await input.dispatchEvent({type:"click"});

        assert.equal(menu.hidden, false);
        assert.ok(menu.children.length > 0);
    }
});

test("inline suggestion selection reaches saved activity", async () => {
    const h = child();

    for (const [name, value] of [
        ["category", "Identity"],
        ["platform", "Microsoft Sentinel"],
        ["query_language", "KQL"]
    ]) {
        const input = h.field(name);

        await input.dispatchEvent({type:"click"});

        const menu = input.parentElement.children.find(
            n => n.className === "hunt-inline-suggestions"
        );

        const option = menu.children.find(
            n => n.textContent === value
        );

        assert.ok(option);
        await option.dispatchEvent({type:"click"});

        assert.equal(input.value, value);
        assert.equal(menu.hidden, true);
    }

    await h.submit();

    const saved = h.channel.sent.at(-1).activity;

    assert.equal(saved.category, "Identity");
    assert.equal(saved.platform, "Microsoft Sentinel");
    assert.equal(saved.query_language, "KQL");
});

test("inline suggestions filter while allowing custom values", async () => {
    const h = child();
    const input = h.field("platform");

    await input.dispatchEvent({type:"click"});

    const menu = input.parentElement.children.find(
        n => n.className === "hunt-inline-suggestions"
    );

    input.value = "Sentinel";
    await input.dispatchEvent({type:"input", bubbles:true});

    assert.equal(menu.children.length, 1);
    assert.equal(menu.children[0].textContent, "Microsoft Sentinel");

    input.value = "Custom Investigation Platform";
    await input.dispatchEvent({type:"input", bubbles:true});

    assert.equal(input.value, "Custom Investigation Platform");

    await h.submit();

    assert.equal(
        h.channel.sent.at(-1).activity.platform,
        "Custom Investigation Platform"
    );
});

test("inline suggestions cannot change disabled pending activity", async () => {
    const h = child();
    const input = h.field("category");

    await input.dispatchEvent({type:"click"});

    const menu = input.parentElement.children.find(
        n => n.className === "hunt-inline-suggestions"
    );

    const option = menu.children.find(n => n.textContent === "Identity");

    await h.submit();
    await option.dispatchEvent({type:"click"});

    assert.equal(input.value, "Network");
});

test("quick input groups all fields into four collapsible sections", () => {
    const h = child();

    const sections = walk(h.host).filter(
        n => n.className === "hunt-quick-section"
    );

    assert.equal(sections.length, 4);

    assert.deepEqual(
        sections.map(n => n.children[0].textContent),
        [
            "Activity Details",
            "Hunting Query",
            "Time & Search Range",
            "Results & Assessment"
        ]
    );

    assert.deepEqual(
        sections.map(n => n.open),
        [true, false, false, false]
    );

    assert.equal(h.field("title").closest("details"), sections[0]);
    assert.equal(h.field("query").closest("details"), sections[1]);
    assert.equal(h.field("input_timezone").closest("details"), sections[2]);
    assert.equal(h.field("findings").closest("details"), sections[3]);

    const save = walk(h.host).find(
        n => n.tagName === "BUTTON" &&
            n.textContent === "Save Activity"
    );

    assert.ok(save);
    assert.equal(save.closest("details"), null);
});

test("collapsed sections retain activity values during submission", async () => {
    const h = child();

    h.field("query_language").value = "KQL";
    h.field("query").value = "DeviceProcessEvents";
    h.field("findings").value = "No suspicious activity observed.";
    h.field("result_count").value = "0";

    const section = h.field("query").closest("details");

    section.open = true;
    section.open = false;

    await h.submit();

    const saved = h.channel.sent.at(-1).activity;

    assert.equal(saved.query_language, "KQL");
    assert.equal(saved.query, "DeviceProcessEvents");
    assert.equal(saved.findings, "No suspicious activity observed.");
    assert.equal(saved.result_count, 0);
});
