#!/usr/bin/env python3
"""
Blender 4.2 procedural 3D Q-version (Chibi / blind-box figurine) matte clay kitten renderer.
Produces smooth transparent 192x192 WebP action sprites for LX04 DeskPetView.
"""
import argparse
import math
import shutil
import subprocess
import sys
from pathlib import Path

import bpy
from mathutils import Vector

ROOT = Path(__file__).resolve().parent.parent
OUT_DIR = ROOT / "android" / "app" / "src" / "main" / "assets" / "pet" / "cat"
WORK_DIR = ROOT / "android" / "build" / "clay-cat-render"
ACTIONS = {
    "idle": (24, 14),
    "pet": (20, 15),
    "feed": (22, 16),
    "play": (22, 16),
    "sleep": (18, 10),
}


def material(name, color, roughness=0.58, subsurface=0.04, metallic=0.0, specular=0.35):
    mat = bpy.data.materials.new(name)
    mat.diffuse_color = (*color, 1.0)
    mat.use_nodes = True
    bsdf = mat.node_tree.nodes.get("Principled BSDF")
    bsdf.inputs["Base Color"].default_value = (*color, 1.0)
    bsdf.inputs["Roughness"].default_value = roughness
    bsdf.inputs["Metallic"].default_value = metallic
    if "Specular IOR Level" in bsdf.inputs:
        bsdf.inputs["Specular IOR Level"].default_value = specular
    if "Subsurface Weight" in bsdf.inputs:
        bsdf.inputs["Subsurface Weight"].default_value = subsurface
    return mat


def finish(obj, name, mat, parent=None):
    obj.name = name
    if mat:
        obj.data.materials.append(mat)
    if hasattr(obj.data, "polygons"):
        for poly in obj.data.polygons:
            poly.use_smooth = True
    if parent:
        world = obj.matrix_world.copy()
        obj.parent = parent
        obj.matrix_world = world
    return obj


def empty(name, loc=(0, 0, 0), parent=None):
    obj = bpy.data.objects.new(name, None)
    bpy.context.collection.objects.link(obj)
    obj.location = loc
    bpy.context.view_layer.update()
    if parent:
        world = obj.matrix_world.copy()
        obj.parent = parent
        obj.matrix_world = world
    return obj


def sphere(name, loc, scale, mat, parent=None, rot=(0, 0, 0), segments=40, rings=24):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=segments, ring_count=rings, location=loc)
    obj = bpy.context.object
    obj.scale = scale
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    obj.rotation_euler = rot
    bpy.context.view_layer.update()
    return finish(obj, name, mat, parent)


def curve(name, points, radius, mat, parent=None):
    data = bpy.data.curves.new(name, "CURVE")
    data.dimensions = "3D"
    data.resolution_u = 18
    data.bevel_depth = radius
    data.bevel_resolution = 5
    data.use_fill_caps = True
    spline = data.splines.new("BEZIER")
    spline.bezier_points.add(len(points) - 1)
    for point, co in zip(spline.bezier_points, points):
        point.co = co
        point.handle_left_type = "AUTO"
        point.handle_right_type = "AUTO"
    obj = bpy.data.objects.new(name, data)
    bpy.context.collection.objects.link(obj)
    bpy.context.view_layer.update()
    return finish(obj, name, mat, parent)


def rounded_ear(name, loc, rot, scale, mat, parent=None):
    """Smooth plush chibi cat ear (subdivided rounded cone, zero boxy edges)."""
    bpy.ops.mesh.primitive_cone_add(vertices=28, radius1=0.34, radius2=0.06, depth=0.62, location=loc)
    obj = bpy.context.object
    obj.scale = scale
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    sub = obj.modifiers.new("SmoothEar", "SUBSURF")
    sub.levels = 2
    sub.render_levels = 2
    bpy.context.view_layer.objects.active = obj
    obj.select_set(True)
    bpy.ops.object.modifier_apply(modifier=sub.name)
    obj.select_set(False)
    obj.rotation_euler = rot
    bpy.context.view_layer.update()
    return finish(obj, name, mat, parent)


def torus(name, loc, major, minor, mat, parent=None):
    bpy.ops.mesh.primitive_torus_add(
        major_radius=major, minor_radius=minor, major_segments=48, minor_segments=14, location=loc
    )
    obj = bpy.context.object
    bpy.context.view_layer.update()
    return finish(obj, name, mat, parent)


def star(name, loc, radius, depth, mat, parent=None):
    outline = []
    for i in range(10):
        angle = math.pi / 2 + i * math.pi / 5
        r = radius if i % 2 == 0 else radius * 0.46
        outline.append((math.cos(angle) * r, math.sin(angle) * r))
    vertices = [(x, -depth / 2, z) for x, z in outline] + [(x, depth / 2, z) for x, z in outline]
    faces = [tuple(reversed(range(10))), tuple(range(10, 20))]
    for i in range(10):
        j = (i + 1) % 10
        faces.append((i, j, j + 10, i + 10))
    mesh = bpy.data.meshes.new(name)
    mesh.from_pydata(vertices, [], faces)
    mesh.update()
    obj = bpy.data.objects.new(name, mesh)
    bpy.context.collection.objects.link(obj)
    obj.location = loc
    bevel = obj.modifiers.new("RoundedStar", "BEVEL")
    bevel.width = 0.012
    bevel.segments = 3
    bpy.context.view_layer.objects.active = obj
    obj.select_set(True)
    bpy.ops.object.modifier_apply(modifier=bevel.name)
    obj.select_set(False)
    bpy.context.view_layer.update()
    return finish(obj, name, mat, parent)


def build_cat():
    bpy.ops.object.select_all(action="SELECT")
    bpy.ops.object.delete(use_global=False)

    # Warm designer blind-box matte vinyl / clay palette
    orange = material("ChibiApricotClay", (0.95, 0.56, 0.24), roughness=0.56, subsurface=0.06)
    orange_deep = material("ChibiCaramelStripe", (0.72, 0.30, 0.09), roughness=0.62, subsurface=0.02)
    cream = material("ChibiMilkCream", (0.99, 0.92, 0.80), roughness=0.58, subsurface=0.05)
    pink_ear = material("ChibiPeachPink", (0.96, 0.56, 0.54), roughness=0.55, subsurface=0.05)
    blush_mat = material("ChibiRosyBlush", (0.98, 0.46, 0.44), roughness=0.68, subsurface=0.04)
    dark = material("ChibiCocoaInk", (0.045, 0.025, 0.018), roughness=0.35, subsurface=0.0)
    eye_mat = material("ChibiGlossEye", (0.012, 0.009, 0.012), roughness=0.08, subsurface=0.0, specular=0.85)
    white_glint = material("ChibiEyeSparkle", (1.0, 0.99, 0.95), roughness=0.05, subsurface=0.0, specular=0.9)
    mouth_pink = material("ChibiCuteMouth", (0.85, 0.30, 0.34), roughness=0.45)
    collar_mat = material("ChibiMintCollar", (0.16, 0.46, 0.38), roughness=0.50)
    gold_mat = material("ChibiHoneyGold", (0.95, 0.64, 0.14), roughness=0.30, metallic=0.35)
    fish_mat = material("ChibiSnackFish", (0.96, 0.72, 0.30), roughness=0.52)

    # Chibi 1.5:1 head-to-body skeleton
    root = empty("Root", (0, 0, 0))
    body = empty("Body", (0, 0, 0.62), root)
    head = empty("Head", (0, -0.02, 1.58), root)
    ear_l = empty("EarL", (-0.64, 0.02, 2.26), head)
    ear_r = empty("EarR", (0.64, 0.02, 2.26), head)
    arm_l = empty("ArmL", (-0.50, -0.18, 0.82), body)
    arm_r = empty("ArmR", (0.50, -0.18, 0.82), body)
    tail = empty("Tail", (0.42, 0.38, 0.38), body)

    # Plump chibi bean torso
    sphere("BeanBody", (0, 0.04, 0.60), (0.64, 0.56, 0.58), orange, body, segments=44, rings=28)
    sphere("CreamBelly", (0, -0.34, 0.58), (0.43, 0.24, 0.40), cream, body)

    # Stubby chibi paws (articulated arms for waving/hugging/cheering!)
    sphere("LeftArm", (-0.64, -0.28, 0.72), (0.21, 0.22, 0.29), orange, arm_l, rot=(0.25, -0.45, 0))
    sphere("LeftPawTip", (-0.70, -0.35, 0.56), (0.18, 0.18, 0.15), cream, arm_l)
    sphere("RightArm", (0.64, -0.28, 0.72), (0.21, 0.22, 0.29), orange, arm_r, rot=(0.25, 0.45, 0))
    sphere("RightPawTip", (0.70, -0.35, 0.56), (0.18, 0.18, 0.15), cream, arm_r)

    # Chubby stub feet
    sphere("LeftFoot", (-0.30, -0.16, 0.14), (0.24, 0.28, 0.14), cream, body)
    sphere("RightFoot", (0.30, -0.16, 0.14), (0.24, 0.28, 0.14), cream, body)

    # Fluffy upward-curled tail (clearly peeking out on the right side!)
    curve(
        "ChibiTail",
        [(0, 0, 0), (0.42, 0.10, 0.16), (0.68, 0.04, 0.54), (0.56, -0.02, 0.90)],
        0.145, orange, tail,
    )
    sphere("TailTipBall", (0.56, -0.02, 0.92), (0.16, 0.16, 0.16), cream, tail)

    # Single baby-smooth squishy mochi head (zero seam!)
    sphere("MochiHead", (0, 0.0, 1.66), (1.06, 0.88, 0.85), orange, head, segments=64, rings=40)
    # Soft cream lower face mask
    sphere("CreamFaceMask", (0, -0.46, 1.37), (0.54, 0.46, 0.34), cream, head, segments=44, rings=26)

    # Prominent plush outward-tilted chibi cat ears perched proudly on top!
    rounded_ear("EarOuterL", (-0.74, 0.0, 2.52), (0.04, 0.52, -0.08), (1.35, 0.85, 1.38), orange, ear_l)
    rounded_ear("EarInnerL", (-0.73, -0.18, 2.48), (0.08, 0.52, -0.08), (0.80, 0.45, 0.92), pink_ear, ear_l)
    rounded_ear("EarOuterR", (0.74, 0.0, 2.52), (0.04, -0.52, 0.08), (1.35, 0.85, 1.38), orange, ear_r)
    rounded_ear("EarInnerR", (0.73, -0.18, 2.48), (0.08, -0.52, 0.08), (0.80, 0.45, 0.92), pink_ear, ear_r)

    # Cute soft forehead tabby stripes
    for x, z_end in [(-0.19, 2.16), (0.0, 2.08), (0.19, 2.16)]:
        curve(
            "Stripe",
            [(x * 0.88, -0.46, 2.41), (x, -0.66, 2.27), (x * 0.94, -0.78, z_end)],
            0.036, orange_deep, head,
        )

    # Sparkling big Chibi eyes (open set)
    open_eyes = []
    happy_eyes = []
    sleep_eyes = []
    for side in (-1, 1):
        ex = side * 0.39
        ey = -0.79
        ez = 1.62
        open_eyes.append(sphere("EyeBall", (ex, ey, ez), (0.165, 0.085, 0.185), eye_mat, head, segments=32, rings=20))
        open_eyes.append(sphere("GlintBig", (ex - 0.048, ey - 0.072, ez + 0.062), (0.056, 0.026, 0.062), white_glint, head, segments=20, rings=12))
        open_eyes.append(sphere("GlintTiny", (ex + 0.052, ey - 0.070, ez - 0.058), (0.026, 0.018, 0.028), white_glint, head, segments=16, rings=10))

        # True curved ^ ^ happy smiling eyes!
        h_arc = curve(
            "HappyEye",
            [(ex - 0.15, ey - 0.03, ez - 0.03), (ex, ey - 0.08, ez + 0.09), (ex + 0.15, ey - 0.03, ez - 0.03)],
            0.032, dark, head,
        )
        h_arc.hide_render = True
        happy_eyes.append(h_arc)

        # True curved u u peaceful sleeping eyes!
        s_arc = curve(
            "SleepEye",
            [(ex - 0.14, ey - 0.03, ez + 0.02), (ex, ey - 0.07, ez - 0.07), (ex + 0.14, ey - 0.03, ez + 0.02)],
            0.028, dark, head,
        )
        s_arc.hide_render = True
        sleep_eyes.append(s_arc)

        # Rosy cute chibi cheek blush
        sphere("Blush", (side * 0.62, -0.71, 1.41), (0.16, 0.045, 0.095), blush_mat, head)

    # Delicate tiny pink button nose + cheerful upward-curved chibi ':3' smile!
    sphere("Nose", (0, -0.905, 1.48), (0.072, 0.045, 0.052), pink_ear, head)
    smile_l = curve("SmileL", [(0, -0.905, 1.43), (-0.075, -0.90, 1.385), (-0.16, -0.86, 1.435)], 0.020, dark, head)
    smile_r = curve("SmileR", [(0, -0.905, 1.43), (0.075, -0.90, 1.385), (0.16, -0.86, 1.435)], 0.020, dark, head)
    mouth_open = sphere("MouthOpen", (0, -0.88, 1.35), (0.082, 0.045, 0.095), mouth_pink, head)
    mouth_open.hide_render = True

    # Mint collar + golden star tag
    torus("Collar", (0, 0.0, 1.02), 0.48, 0.052, collar_mat, body)
    sphere("StarTag", (0, -0.52, 0.96), (0.155, 0.055, 0.155), gold_mat, body)
    star("TagStar", (0, -0.58, 0.96), 0.088, 0.022, cream, body)

    # Cute 3D golden fish snack held neatly in front of tummy/mouth during feed!
    snack = empty("SnackFish", (0, -0.82, 1.12), body)
    sphere("FishBody", (0, -0.82, 1.12), (0.18, 0.08, 0.10), fish_mat, snack)
    rounded_ear("FishTail", (0.20, -0.82, 1.12), (0, 0, -math.pi / 2), (0.35, 0.25, 0.30), fish_mat, snack)
    snack_objs = [o for o in bpy.data.objects if o.parent == snack]
    for o in snack_objs:
        o.hide_render = True

    pivots = {
        "root": root,
        "body": body,
        "head": head,
        "ear_l": ear_l,
        "ear_r": ear_r,
        "arm_l": arm_l,
        "arm_r": arm_r,
        "tail": tail,
        "snack": snack,
    }
    rest_locs = {k: obj.location.copy() for k, obj in pivots.items()}
    return {
        **pivots,
        "rest_locs": rest_locs,
        "open_eyes": open_eyes,
        "happy_eyes": happy_eyes,
        "sleep_eyes": sleep_eyes,
        "mouth_open": mouth_open,
        "snack_objs": snack_objs,
    }


def setup_scene():
    scene = bpy.context.scene
    scene.render.engine = "CYCLES"
    try:
        prefs = bpy.context.preferences.addons["cycles"].preferences
        prefs.compute_device_type = "METAL"
        prefs.get_devices()
        for dev in prefs.devices:
            if dev.type == "METAL":
                dev.use = True
                scene.cycles.device = "GPU"
    except Exception:
        pass

    scene.cycles.samples = 24
    scene.cycles.use_denoising = True
    scene.cycles.max_bounces = 6
    scene.cycles.diffuse_bounces = 3
    scene.cycles.glossy_bounces = 3
    scene.render.resolution_x = 192
    scene.render.resolution_y = 192
    scene.render.resolution_percentage = 100
    scene.render.image_settings.file_format = "PNG"
    scene.render.image_settings.color_mode = "RGBA"
    scene.render.image_settings.color_depth = "8"
    scene.render.film_transparent = True
    scene.render.use_file_extension = True
    scene.view_settings.view_transform = "AgX"
    try:
        scene.view_settings.look = "AgX - Punchy"
    except TypeError:
        pass

    world = bpy.data.worlds.new("ChibiStudio")
    world.use_nodes = True
    world.node_tree.nodes["Background"].inputs["Color"].default_value = (1.0, 0.96, 0.90, 1.0)
    world.node_tree.nodes["Background"].inputs["Strength"].default_value = 0.45
    scene.world = world

    def area(name, loc, energy, color, size, target=(0, 0, 1.3)):
        data = bpy.data.lights.new(name, "AREA")
        data.energy = energy
        data.color = color
        data.shape = "DISK"
        data.size = size
        obj = bpy.data.objects.new(name, data)
        bpy.context.collection.objects.link(obj)
        obj.location = loc
        obj.rotation_euler = (Vector(target) - obj.location).to_track_quat("-Z", "Y").to_euler()

    area("WarmKey", (-3.2, -5.0, 5.6), 460, (1.0, 0.92, 0.82), 4.2)
    area("SoftFill", (4.2, -3.5, 3.2), 290, (0.90, 0.94, 1.0), 3.6)
    area("CreamRim", (0.8, 3.6, 5.0), 420, (1.0, 0.84, 0.62), 3.2)

    cam_data = bpy.data.cameras.new("ChibiCamera")
    cam = bpy.data.objects.new("ChibiCamera", cam_data)
    bpy.context.collection.objects.link(cam)
    # Cute slight 3/4 front-facing toy portrait angle with room for big ears & jump!
    cam.location = (1.35, -9.2, 2.35)
    target = Vector((0.0, 0.0, 1.46))
    cam.rotation_euler = (target - cam.location).to_track_quat("-Z", "Y").to_euler()
    cam_data.type = "ORTHO"
    cam_data.ortho_scale = 4.05
    scene.camera = cam
    return scene


def set_eye_mode(parts, mode):
    # mode: "open" | "happy" | "sleep"
    for o in parts["open_eyes"]:
        o.hide_render = (mode != "open")
    for o in parts["happy_eyes"]:
        o.hide_render = (mode != "happy")
    for o in parts["sleep_eyes"]:
        o.hide_render = (mode != "sleep")


def reset_pose(parts):
    for key, rest in parts["rest_locs"].items():
        obj = parts[key]
        obj.location = rest.copy()
        obj.rotation_euler = (0, 0, 0)
        obj.scale = (1, 1, 1)
    parts["mouth_open"].hide_render = True
    parts["mouth_open"].scale = (1, 1, 1)
    for o in parts["snack_objs"]:
        o.hide_render = True
    set_eye_mode(parts, "open")


def pose(parts, action, u):
    reset_pose(parts)
    root = parts["root"]
    body = parts["body"]
    head = parts["head"]
    ear_l = parts["ear_l"]
    ear_r = parts["ear_r"]
    arm_l = parts["arm_l"]
    arm_r = parts["arm_r"]
    tail = parts["tail"]
    wave = math.sin(u * math.tau)

    if action == "idle":
        # Playful breathing + gentle curious head tilt + cute ear twitch + periodic blink
        breath = math.sin(u * math.tau)
        body.scale = (1 - breath * 0.015, 1 - breath * 0.015, 1 + breath * 0.03)
        head.location.z += breath * 0.03
        head.rotation_euler.y = 0.06 + math.sin(u * math.tau) * 0.06
        head.rotation_euler.z = math.sin(u * math.tau) * 0.04
        arm_r.rotation_euler.x = -0.15 + math.sin(u * math.tau) * 0.14
        arm_l.rotation_euler.x = -0.10 - math.sin(u * math.tau) * 0.08
        ear_r.rotation_euler.y = -0.08 * max(0.0, math.sin(u * math.tau * 2))
        tail.rotation_euler.z = wave * 0.22
        if 0.45 <= u <= 0.54:
            set_eye_mode(parts, "sleep")
        else:
            set_eye_mode(parts, "open")

    elif action == "pet":
        # Super happy chibi squint ^ ^, squishy lean, both little paws lifted joyfully!
        press = math.sin(math.pi * u)
        body.scale = (1 + press * 0.06, 1 + press * 0.04, 1 - press * 0.08)
        head.location.z -= press * 0.09
        head.rotation_euler.y = 0.16 * math.sin(u * math.tau)
        head.rotation_euler.x = 0.08 * press
        ear_l.rotation_euler.y = 0.16 * press
        ear_r.rotation_euler.y = -0.16 * press
        arm_l.rotation_euler.x = -0.95 * press
        arm_l.rotation_euler.y = -0.35 * press
        arm_r.rotation_euler.x = -0.95 * press
        arm_r.rotation_euler.y = 0.35 * press
        tail.rotation_euler.z = math.sin(u * math.tau * 3) * 0.34
        set_eye_mode(parts, "happy")

    elif action == "feed":
        # Holding cute 3D golden fish with both paws & happily munching!
        chew = abs(math.sin(u * math.tau * 3.5))
        for o in parts["snack_objs"]:
            o.hide_render = False
        parts["snack"].location.z += chew * 0.08
        parts["snack"].rotation_euler.z = math.sin(u * math.tau * 3) * 0.12
        arm_l.rotation_euler.x = -0.85
        arm_l.rotation_euler.z = 0.45
        arm_r.rotation_euler.x = -0.85
        arm_r.rotation_euler.z = -0.45
        head.location.z -= 0.04 - chew * 0.03
        head.rotation_euler.x = -0.10 + chew * 0.08
        parts["mouth_open"].hide_render = chew < 0.35
        parts["mouth_open"].scale = (0.85 + chew * 0.3, 1.0, 0.7 + chew * 0.5)
        tail.rotation_euler.z = math.sin(u * math.tau * 2.5) * 0.28
        set_eye_mode(parts, "happy" if chew > 0.5 else "open")

    elif action == "play":
        # Energetic chibi hop with both paws cheered up high (\o/) and sparkling eyes!
        jump = abs(math.sin(u * math.tau * 1.5))
        landing = max(0.0, 1.0 - jump * 4.0)
        root.location.z = jump * 0.36
        root.location.x = math.sin(u * math.tau) * 0.16
        root.rotation_euler.y = math.sin(u * math.tau) * 0.10
        body.scale = (1 + landing * 0.08 - jump * 0.03, 1 + landing * 0.05, 1 - landing * 0.11 + jump * 0.06)
        arm_l.rotation_euler.x = -1.35 * jump - 0.25
        arm_l.rotation_euler.y = -0.45 * jump
        arm_r.rotation_euler.x = -1.35 * jump - 0.25
        arm_r.rotation_euler.y = 0.45 * jump
        ear_l.rotation_euler.y = -0.12 * jump
        ear_r.rotation_euler.y = 0.12 * jump
        tail.rotation_euler.z = math.sin(u * math.tau * 4) * 0.36
        set_eye_mode(parts, "happy" if jump > 0.65 else "open")

    elif action == "sleep":
        # Cozy curled squishy mochi loaf with peaceful u u eyes
        breath = math.sin(u * math.tau)
        body.location.z -= 0.12
        body.scale = (1.14 - breath * 0.015, 1.08, 0.76 + breath * 0.035)
        head.location.z -= 0.30 + breath * 0.02
        head.location.y -= 0.06
        head.rotation_euler.y = 0.20
        head.rotation_euler.x = -0.10
        ear_l.rotation_euler.y = 0.22
        ear_r.rotation_euler.y = -0.18
        arm_l.rotation_euler.x = -0.25
        arm_r.rotation_euler.x = -0.25
        tail.rotation_euler.z = -0.42 + wave * 0.04
        set_eye_mode(parts, "sleep")


def convert_to_webp():
    cwebp = shutil.which("cwebp") or "/opt/homebrew/bin/cwebp"
    ffmpeg = shutil.which("ffmpeg") or "/opt/local/bin/ffmpeg"
    for png in sorted(WORK_DIR.glob("*.png")):
        if png.name.startswith("preview_"):
            continue
        output = OUT_DIR / (png.stem + ".webp")
        if Path(cwebp).exists():
            subprocess.run([cwebp, "-quiet", "-q", "85", "-m", "6", str(png), "-o", str(output)], check=True)
        else:
            subprocess.run([
                ffmpeg, "-loglevel", "error", "-y", "-i", str(png),
                "-c:v", "libwebp", "-quality", "86", "-compression_level", "6",
                str(output),
            ], check=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--previews-only", action="store_true")
    cli_args = sys.argv[sys.argv.index("--") + 1 :] if "--" in sys.argv else []
    args = parser.parse_args(cli_args)
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    WORK_DIR.mkdir(parents=True, exist_ok=True)
    parts = build_cat()
    scene = setup_scene()

    if args.previews_only:
        for act, u in [("idle", 0.1), ("pet", 0.5), ("feed", 0.4), ("play", 0.33), ("sleep", 0.5)]:
            pose(parts, act, u)
            scene.render.filepath = str(WORK_DIR / f"preview_{act}.png")
            bpy.ops.render.render(write_still=True)
        print("Rendered 5 Q-version preview frames", flush=True)
        return

    for action, (count, _) in ACTIONS.items():
        for index in range(count):
            pose(parts, action, index / count)
            scene.render.filepath = str(WORK_DIR / f"{action}_{index:03d}.png")
            bpy.ops.render.render(write_still=True)
        print(f"Rendered {action}: {count} frames", flush=True)
    convert_to_webp()
    print(f"WebP assets written to {OUT_DIR}", flush=True)


if __name__ == "__main__":
    main()
