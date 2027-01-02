// Command metalhdr generates platform/apple/shaders_scene_gen.go, the scene.h header the Metal
// shaders are compiled against, directly from the Go scene types, enums, and Apple renderer
// input-index constants.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode"

	gpui "github.com/megascan/gpui-go"
)

type enumItem struct {
	name  string
	value int64
}

type enumDef struct {
	name  string
	items []enumItem
}

type scalarDef struct {
	cName  string
	cBase  string
	goType reflect.Type
}

type structDef struct {
	cName  string
	goType reflect.Type
}

type rendererEnumSpec struct {
	enumName string
	prefix   string
}

var rendererEnumSpecs = []rendererEnumSpec{
	{enumName: "GlobalInputIndex", prefix: "globalInputIndex"},
	{enumName: "PathTileInputIndex", prefix: "pathTileInputIndex"},
	{enumName: "QuadInputIndex", prefix: "quadInputIndex"},
	{enumName: "ShadowInputIndex", prefix: "shadowInputIndex"},
	{enumName: "SpriteInputIndex", prefix: "spriteInputIndex"},
	{enumName: "SurfaceInputIndex", prefix: "surfaceInputIndex"},
	{enumName: "UnderlineInputIndex", prefix: "underlineInputIndex"},
}

var sceneEnums = []enumDef{
	{
		name: "AtlasTextureKind",
		items: []enumItem{
			{name: "Monochrome", value: int64(gpui.AtlasTextureKindMonochrome)},
			{name: "Polychrome", value: int64(gpui.AtlasTextureKindPolychrome)},
			{name: "Subpixel", value: int64(gpui.AtlasTextureKindSubpixel)},
		},
	},
	{
		name: "BackgroundTag",
		items: []enumItem{
			{name: "Solid", value: int64(gpui.BackgroundTagSolid)},
			{name: "LinearGradient", value: int64(gpui.BackgroundTagLinearGradient)},
			{name: "PatternSlash", value: int64(gpui.BackgroundTagPatternSlash)},
			{name: "Checkerboard", value: int64(gpui.BackgroundTagCheckerboard)},
		},
	},
	{
		name: "BorderStyle",
		items: []enumItem{
			{name: "Solid", value: int64(gpui.BorderStyleSolid)},
			{name: "Dashed", value: int64(gpui.BorderStyleDashed)},
		},
	},
	{
		name: "ColorSpace",
		items: []enumItem{
			{name: "Srgb", value: int64(gpui.ColorSpaceSrgb)},
			{name: "Oklab", value: int64(gpui.ColorSpaceOklab)},
		},
	},
}

var scalarDefs = []scalarDef{
	{cName: "Pixels", cBase: "float", goType: reflect.TypeFor[gpui.Pixels]()},
	{cName: "DevicePixels", cBase: "int32_t", goType: reflect.TypeFor[gpui.DevicePixels]()},
	{cName: "ScaledPixels", cBase: "float", goType: reflect.TypeFor[gpui.ScaledPixels]()},
	{cName: "PaddedBool32", cBase: "uint32_t", goType: reflect.TypeFor[gpui.PaddedBool32]()},
	{cName: "DrawOrder", cBase: "uint32_t", goType: reflect.TypeFor[gpui.DrawOrder]()},
	{cName: "SpriteAnimationId", cBase: "uint32_t", goType: reflect.TypeFor[gpui.SpriteAnimationID]()},
}

var sceneStructs = []structDef{
	{cName: "Hsla", goType: reflect.TypeFor[gpui.Hsla]()},
	{cName: "AtlasTextureId", goType: reflect.TypeFor[gpui.AtlasTextureID]()},
	{cName: "TileId", goType: reflect.TypeFor[gpui.TileID]()},
	{cName: "Point_DevicePixels", goType: reflect.TypeFor[gpui.Point[gpui.DevicePixels]]()},
	{cName: "Size_DevicePixels", goType: reflect.TypeFor[gpui.Size[gpui.DevicePixels]]()},
	{cName: "Bounds_DevicePixels", goType: reflect.TypeFor[gpui.Bounds[gpui.DevicePixels]]()},
	{cName: "AtlasTile", goType: reflect.TypeFor[gpui.AtlasTile]()},
	{cName: "Point_f32", goType: reflect.TypeFor[gpui.Point[float32]]()},
	{cName: "PathTile", goType: reflect.TypeFor[gpui.PathTile]()},
	{cName: "PathCurve", goType: reflect.TypeFor[gpui.PathCurve]()},
	{cName: "Point_ScaledPixels", goType: reflect.TypeFor[gpui.Point[gpui.ScaledPixels]]()},
	{cName: "Size_ScaledPixels", goType: reflect.TypeFor[gpui.Size[gpui.ScaledPixels]]()},
	{cName: "Bounds_ScaledPixels", goType: reflect.TypeFor[gpui.Bounds[gpui.ScaledPixels]]()},
	{cName: "ContentMask_ScaledPixels", goType: reflect.TypeFor[gpui.ContentMask[gpui.ScaledPixels]]()},
	{cName: "LinearColorStop", goType: reflect.TypeFor[gpui.LinearColorStop]()},
	{cName: "Background", goType: reflect.TypeFor[gpui.Background]()},
	{cName: "PathPaint", goType: reflect.TypeFor[gpui.PathPaint]()},
	{cName: "Corners_ScaledPixels", goType: reflect.TypeFor[gpui.Corners[gpui.ScaledPixels]]()},
	{cName: "Shadow", goType: reflect.TypeFor[gpui.Shadow]()},
	{cName: "Underline", goType: reflect.TypeFor[gpui.Underline]()},
	{cName: "Edges_ScaledPixels", goType: reflect.TypeFor[gpui.Edges[gpui.ScaledPixels]]()},
	{cName: "Quad", goType: reflect.TypeFor[gpui.Quad]()},
	{cName: "TransformationMatrix", goType: reflect.TypeFor[gpui.TransformationMatrix]()},
	{cName: "MonochromeSprite", goType: reflect.TypeFor[gpui.MonochromeSprite]()},
	{cName: "PolychromeSprite", goType: reflect.TypeFor[gpui.PolychromeSprite]()},
}

var enumTypeNames = map[reflect.Type]string{
	reflect.TypeFor[gpui.AtlasTextureKind](): "AtlasTextureKind",
	reflect.TypeFor[gpui.BackgroundTag]():    "BackgroundTag",
	reflect.TypeFor[gpui.BorderStyle]():      "BorderStyle",
	reflect.TypeFor[gpui.ColorSpace]():       "ColorSpace",
}

func main() {
	renderer := flag.String("renderer", "metal_renderer.go", "path to platform/apple/metal_renderer.go")
	out := flag.String("out", "shaders_scene_gen.go", "generated Go file")
	flag.Parse()
	header, err := generate(*renderer)
	if err != nil {
		fmt.Fprintf(os.Stderr, "metalhdr: %v\n", err)
		os.Exit(1)
	}
	src, err := render(header)
	if err != nil {
		fmt.Fprintf(os.Stderr, "metalhdr: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "metalhdr: %v\n", err)
		os.Exit(1)
	}
}

type astField struct {
	name string
	typ  string
}

func generate(rendererPath string) (string, error) {
	rendererEnums, surfaceFields, err := parseRenderer(rendererPath)
	if err != nil {
		return "", err
	}
	scalarByType := make(map[reflect.Type]string, len(scalarDefs))
	for _, s := range scalarDefs {
		if s.cName == "DrawOrder" {
			continue
		}
		scalarByType[s.goType] = s.cName
	}
	structByType := make(map[reflect.Type]string, len(sceneStructs))
	for _, s := range sceneStructs {
		structByType[s.goType] = s.cName
	}

	var b strings.Builder
	b.WriteString("#ifndef SCENE_H\n#define SCENE_H\n\n")

	for _, e := range sceneEnums {
		writeEnum(&b, e)
	}
	for _, e := range rendererEnums {
		writeEnum(&b, e)
	}
	for _, s := range scalarDefs {
		fmt.Fprintf(&b, "typedef %s %s;\n", s.cBase, s.cName)
	}
	b.WriteString("\n")

	for _, s := range sceneStructs {
		if err := writeReflectStruct(&b, s, scalarByType, structByType); err != nil {
			return "", err
		}
	}

	fmt.Fprintf(&b, "typedef struct SurfaceBounds {\n")
	for _, f := range surfaceFields {
		fmt.Fprintf(&b, "  %s %s;\n", f.typ, f.name)
	}
	b.WriteString("} SurfaceBounds;\n\n")
	b.WriteString("#endif  /* SCENE_H */\n")
	return b.String(), nil
}

func writeEnum(b *strings.Builder, e enumDef) {
	fmt.Fprintf(b, "typedef enum %s {\n", e.name)
	for _, item := range e.items {
		fmt.Fprintf(b, "  %s_%s = %d,\n", e.name, item.name, item.value)
	}
	fmt.Fprintf(b, "} %s;\n\n", e.name)
}

func writeReflectStruct(b *strings.Builder, s structDef, scalarByType, structByType map[reflect.Type]string) error {
	fmt.Fprintf(b, "typedef struct %s {\n", s.cName)
	if s.goType.Kind() != reflect.Struct {
		cType, err := cBaseType(s.goType)
		if err != nil {
			return fmt.Errorf("struct %s: %w", s.cName, err)
		}
		fmt.Fprintf(b, "  %s _0;\n", cType)
		fmt.Fprintf(b, "} %s;\n\n", s.cName)
		return nil
	}
	for i := range s.goType.NumField() {
		f := s.goType.Field(i)
		cName := toSnakeCase(f.Name)
		if f.Name == "Order" && f.Type.Kind() == reflect.Uint32 && f.Type.PkgPath() == "" {
			fmt.Fprintf(b, "  DrawOrder %s;\n", cName)
			continue
		}
		cType, dims, err := cFieldType(f.Type, scalarByType, structByType)
		if err != nil {
			return fmt.Errorf("struct %s.%s: %w", s.cName, f.Name, err)
		}
		fmt.Fprintf(b, "  %s %s%s;\n", cType, cName, dims)
	}
	fmt.Fprintf(b, "} %s;\n\n", s.cName)
	return nil
}

func cFieldType(t reflect.Type, scalarByType, structByType map[reflect.Type]string) (string, string, error) {
	var dims strings.Builder
	for t.Kind() == reflect.Array {
		fmt.Fprintf(&dims, "[%d]", t.Len())
		t = t.Elem()
	}
	if name, ok := enumTypeNames[t]; ok {
		return "enum " + name, dims.String(), nil
	}
	if name, ok := structByType[t]; ok {
		return "struct " + name, dims.String(), nil
	}
	if name, ok := scalarByType[t]; ok {
		return name, dims.String(), nil
	}
	base, err := cBaseType(t)
	if err != nil {
		return "", "", err
	}
	return base, dims.String(), nil
}

func cBaseType(t reflect.Type) (string, error) {
	switch t.Kind() {
	case reflect.Float32:
		return "float", nil
	case reflect.Int32:
		return "int32_t", nil
	case reflect.Uint32:
		return "uint32_t", nil
	default:
		return "", fmt.Errorf("unsupported Go type %s", t)
	}
}

func toSnakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || nextLower {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parseRenderer(path string) ([]enumDef, []astField, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	consts := map[string]int64{}
	enumItems := make(map[string][]enumItem, len(rendererEnumSpecs))
	var surfaceFields []astField

	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		switch gd.Tok {
		case token.CONST:
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, ident := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					val, ok := evalConstInt(vs.Values[i], consts)
					if !ok {
						continue
					}
					consts[ident.Name] = val
					for _, es := range rendererEnumSpecs {
						if suffix, found := strings.CutPrefix(ident.Name, es.prefix); found && suffix != "" {
							enumItems[es.enumName] = append(enumItems[es.enumName], enumItem{name: suffix, value: val})
						}
					}
				}
			}
		case token.TYPE:
			for _, spec := range gd.Specs {
				ts := spec.(*ast.TypeSpec)
				if ts.Name.Name != "SurfaceBounds" {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					return nil, nil, fmt.Errorf("%s: SurfaceBounds is not a struct", path)
				}
				for _, field := range st.Fields.List {
					cTyp, err := astTypeToC(field.Type)
					if err != nil {
						return nil, nil, fmt.Errorf("%s: SurfaceBounds field: %w", path, err)
					}
					for _, name := range field.Names {
						surfaceFields = append(surfaceFields, astField{name: toSnakeCase(name.Name), typ: cTyp})
					}
				}
			}
		}
	}

	enums := make([]enumDef, 0, len(rendererEnumSpecs))
	for _, es := range rendererEnumSpecs {
		items := enumItems[es.enumName]
		if len(items) == 0 {
			return nil, nil, fmt.Errorf("%s: no constants found for %s (prefix %s)", path, es.enumName, es.prefix)
		}
		enums = append(enums, enumDef{name: es.enumName, items: items})
	}
	if len(surfaceFields) == 0 {
		return nil, nil, fmt.Errorf("%s: SurfaceBounds struct not found", path)
	}
	return enums, surfaceFields, nil
}

func evalConstInt(expr ast.Expr, consts map[string]int64) (int64, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.INT {
			return 0, false
		}
		v, err := strconv.ParseInt(e.Value, 0, 64)
		return v, err == nil
	case *ast.Ident:
		v, ok := consts[e.Name]
		return v, ok
	case *ast.BinaryExpr:
		l, lok := evalConstInt(e.X, consts)
		r, rok := evalConstInt(e.Y, consts)
		if !lok || !rok {
			return 0, false
		}
		switch e.Op {
		case token.ADD:
			return l + r, true
		case token.SUB:
			return l - r, true
		}
	}
	return 0, false
}

func astTypeToC(expr ast.Expr) (string, error) {
	switch e := expr.(type) {
	case *ast.IndexExpr:
		base, err := astIdentName(e.X)
		if err != nil {
			return "", err
		}
		arg, err := astIdentName(e.Index)
		if err != nil {
			return "", err
		}
		return "struct " + base + "_" + arg, nil
	default:
		name, err := astIdentName(expr)
		if err != nil {
			return "", err
		}
		return "struct " + name, nil
	}
}

func astIdentName(expr ast.Expr) (string, error) {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name, nil
	case *ast.SelectorExpr:
		return e.Sel.Name, nil
	default:
		return "", fmt.Errorf("unsupported AST type %T", expr)
	}
}

func render(header string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by metalhdr; DO NOT EDIT.\n\n//go:build darwin\n\npackage apple\n\n")
	b.WriteString("const sceneHeader = ")
	b.WriteString(strconv.Quote(header))
	b.WriteString("\n")
	return format.Source(b.Bytes())
}
