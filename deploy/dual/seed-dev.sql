-- Run as the dev login after admin init, before starting the service.
DO $seed$
DECLARE
    race bigint;
    track bigint;
    team bigint;
    captain bigint;
    kind text;
    label text;
    n integer := 0;
    result numeric(12,3);
BEGIN
    IF current_database() <> 'smartcar_dev' OR session_user <> 'smartcar_dev'
       OR current_schema IS DISTINCT FROM 'smartcar_dev' THEN
        RAISE EXCEPTION '仅可在开发库、开发角色和开发模式下初始化';
    END IF;
    IF EXISTS (SELECT FROM races) OR (SELECT count(*) FROM users) <> 1
       OR NOT EXISTS (SELECT FROM users WHERE role='root' AND student_id='admin') THEN
        RAISE EXCEPTION '仅可在刚完成 admin init 的空开发站初始化';
    END IF;
    INSERT INTO races(title,details,reg_start,reg_end,minimum,maximum,fields,board,
                      self_submit,submit_start,submit_end,submit_limit,xinda)
    VALUES ('信达杯 · 开发站演示赛','仅供测试，队伍和成绩均为虚构数据。',
            now()-interval '1 day',now()+interval '1 year',1,2,'{}',true,
            true,now()-interval '1 day',now()+interval '1 year',10,true)
    RETURNING id INTO race;

    FOREACH kind IN ARRAY ARRAY['光电组','电磁组','镜头组'] LOOP
        INSERT INTO race_tracks(race_id,name,unit,ascending)
        VALUES (race,kind,'秒',true) RETURNING id INTO track;
        FOREACH label IN ARRAY ARRAY['流星','逐风','闪电','极光','晨曦'] LOOP
            n := n+1;
            result := 25 + (n*7319 % 19000)/1000.0;
            INSERT INTO users(name,qq,grade,student_id,class,phone,password_hash,disabled)
            VALUES ('演示队长'||n,'demo-'||n,'演示','demo-'||n,'演示班','','!',true)
            RETURNING id INTO captain;
            INSERT INTO race_teams(track_id,name,score,manual_score,manual_at)
            VALUES (track,label||'队',result,result,now()) RETURNING id INTO team;
            INSERT INTO race_members(track_id,team_id,user_id,position,answers)
            VALUES (track,team,captain,1,'{}');
        END LOOP;
    END LOOP;
END $seed$;
